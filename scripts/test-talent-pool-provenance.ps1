$ErrorActionPreference = "Stop"

$root = Split-Path $PSScriptRoot -Parent

$migration = @(
    Get-ChildItem "$root/migrations" -Filter "000077*.up.sql"
)

if ($migration.Count -ne 1) {
    throw "Migration 77 unavailable"
}

$suffix = [guid]::NewGuid().ToString("N").Substring(0,12)
$container = "jobira-provenance-$suffix"
$password = [guid]::NewGuid().ToString("N")
$created = $false

function Invoke-TestSQL {
    param([string]$SQL)

    $SQL | docker exec -i $container `
        psql -X -U postgres `
        -d provenance_test `
        -v ON_ERROR_STOP=1

    if ($LASTEXITCODE -ne 0) {
        throw "SQL acceptance failed"
    }
}

try {
    Write-Host "`n--- GROUP 1: DISPOSABLE DATABASE ---"

    docker run -d `
        --name $container `
        --network none `
        -e "POSTGRES_PASSWORD=$password" `
        -e "POSTGRES_DB=provenance_test" `
        postgres:18.3

    if ($LASTEXITCODE -ne 0) {
        throw "Database creation failed"
    }

    $created = $true
    $ready = $false

    for ($i=0;$i -lt 60;$i++) {
        docker exec $container pg_isready `
            -h 127.0.0.1 `
            -U postgres `
            -d provenance_test | Out-Null

        if ($LASTEXITCODE -eq 0) {
            $ready = $true
            break
        }

        Start-Sleep -Seconds 1
    }

    if (-not $ready) {
        throw "Database startup failed"
    }

    Write-Host "`n--- GROUP 2: FIXTURE AND MIGRATION ---"

    Invoke-TestSQL @"
CREATE TABLE public.company_talent_pool (
    id BIGINT PRIMARY KEY,
    status TEXT NOT NULL
);

CREATE TABLE public.applications (
    id BIGINT PRIMARY KEY
);

CREATE TABLE public.job_invitations (
    id BIGINT PRIMARY KEY
);

INSERT INTO public.company_talent_pool VALUES
    (90,'accepted'),
    (91,'accepted');
"@

    docker cp $migration[0].FullName `
        "${container}:/tmp/provenance.sql"

    if ($LASTEXITCODE -ne 0) {
        throw "Migration copy failed"
    }

    docker exec $container `
        psql -X -U postgres `
        -d provenance_test `
        -v ON_ERROR_STOP=1 `
        -f /tmp/provenance.sql

    if ($LASTEXITCODE -ne 0) {
        throw "Migration failed"
    }

    Invoke-TestSQL @"
INSERT INTO public.applications
    (id,talent_pool_entry_id)
VALUES (40,90),(41,NULL);

INSERT INTO public.job_invitations
    (id,talent_pool_entry_id)
VALUES (60,90),(61,NULL);
"@

    Write-Host "`n--- GROUP 3: IMMUTABLE ATTRIBUTION ---"

    Invoke-TestSQL @"
DO `$test`$
DECLARE
    statement TEXT;
    rejected BOOLEAN;
    passed INTEGER := 0;
BEGIN
    FOREACH statement IN ARRAY ARRAY[
        'UPDATE public.applications SET talent_pool_entry_id=NULL WHERE id=40',
        'UPDATE public.applications SET talent_pool_entry_id=91 WHERE id=40',
        'UPDATE public.job_invitations SET talent_pool_entry_id=NULL WHERE id=60',
        'UPDATE public.job_invitations SET talent_pool_entry_id=91 WHERE id=60'
    ]
    LOOP
        rejected := FALSE;

        BEGIN
            EXECUTE statement;
        EXCEPTION
            WHEN SQLSTATE 'P0001' OR SQLSTATE '23514' THEN
                rejected := TRUE;
        END;

        IF NOT rejected THEN
            RAISE EXCEPTION 'Prohibited mutation succeeded: %',statement;
        END IF;

        passed := passed + 1;
        RAISE NOTICE 'PASS: %',statement;
    END LOOP;

    IF passed <> 4 THEN
        RAISE EXCEPTION 'Incomplete immutability acceptance';
    END IF;
END
`$test`$;
"@

    Write-Host "`n--- GROUP 4: REFERENTIAL INTEGRITY ---"

    Invoke-TestSQL @"
DO `$test`$
DECLARE
    rejected BOOLEAN := FALSE;
    error_code TEXT;
BEGIN
    BEGIN
        DELETE FROM public.company_talent_pool WHERE id=90;
    EXCEPTION
        WHEN SQLSTATE '23001' OR SQLSTATE '23503' THEN
            GET STACKED DIAGNOSTICS error_code = RETURNED_SQLSTATE;
            rejected := TRUE;
            RAISE NOTICE 'PASS: referenced deletion denied, SQLSTATE %',error_code;
    END;

    IF NOT rejected THEN
        RAISE EXCEPTION 'Referenced deletion succeeded';
    END IF;

    rejected := FALSE;

    BEGIN
        INSERT INTO public.applications
            (id,talent_pool_entry_id)
        VALUES (42,999);
    EXCEPTION
        WHEN SQLSTATE '23503' THEN
            rejected := TRUE;
            RAISE NOTICE 'PASS: unknown provenance denied';
    END;

    IF NOT rejected THEN
        RAISE EXCEPTION 'Invalid provenance accepted';
    END IF;
END
`$test`$;
"@

    Write-Host "`n--- GROUP 5: HISTORICAL PROTECTION ---"

    Invoke-TestSQL @"
DO `$test`$
BEGIN
    UPDATE public.company_talent_pool
    SET status='removed'
    WHERE id=90;

    IF NOT EXISTS (
        SELECT 1
        FROM public.applications a
        JOIN public.job_invitations i
          ON i.talent_pool_entry_id=a.talent_pool_entry_id
        JOIN public.company_talent_pool p
          ON p.id=a.talent_pool_entry_id
        WHERE a.id=40
          AND i.id=60
          AND p.id=90
          AND p.status='removed'
    ) THEN
        RAISE EXCEPTION 'Historical provenance lost';
    END IF;

    RAISE NOTICE 'PASS: historical provenance preserved';

    IF NOT EXISTS (
        SELECT 1 FROM public.applications
        WHERE id=41 AND talent_pool_entry_id IS NULL
    ) OR NOT EXISTS (
        SELECT 1 FROM public.job_invitations
        WHERE id=61 AND talent_pool_entry_id IS NULL
    ) THEN
        RAISE EXCEPTION 'Ordinary marketplace attribution changed';
    END IF;

    RAISE NOTICE 'PASS: ordinary marketplace unaffected';

    DELETE FROM public.company_talent_pool WHERE id=91;

    IF NOT FOUND THEN
        RAISE EXCEPTION 'Unreferenced deletion failed';
    END IF;

    RAISE NOTICE 'PASS: unreferenced deletion allowed';
END
`$test`$;
"@

    Write-Host "`n--- GROUP 6: ACCEPTANCE SUMMARY ---"
    Write-Host "Provenance behavioural scenarios: 9/9"
    Write-Host "Original migration SQL: GREEN"
    Write-Host "Existing Jobira databases accessed: 0"
    Write-Host "Production migrations modified: 0"
}
finally {
    if ($created) {
        docker rm -f -v $container

        if ($LASTEXITCODE -ne 0) {
            throw "Container cleanup failed"
        }

        Write-Host "Disposable container cleanup: GREEN"
    }
}