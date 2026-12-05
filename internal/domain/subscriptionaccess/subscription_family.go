package subscriptionaccess

// validSubscriptionFamilySQL validates the commercial
// subscription family independently of authentication roles.
const validSubscriptionFamilySQL = `
    COALESCE(
        (sp.is_active = true OR us.status = 'active')
        AND (
            (sp.role_type = 'cleaner'
                AND sp.plan_type IN ('solo', 'duo', 'small_team'))
            OR (sp.role_type = 'company'
                AND sp.plan_type = 'company')
            OR (sp.role_type = 'recruiter'
                AND sp.plan_type = 'recruiter')
            OR (sp.role_type = 'client'
                AND sp.plan_type IN ('household', 'business_client'))
        ),
        false
    )
`

// cleanerPaidAccessSQL preserves paid application access
// for cleaner families and cleaning companies.
const cleanerPaidAccessSQL = `
    (` + validSubscriptionFamilySQL + `)
    AND sp.role_type IN ('cleaner', 'company')
    AND sp.application_limit > 0
`

// postingPaidAccessSQL requires an eligible subscription
// family and the configured posting entitlement.
const postingPaidAccessSQL = `
    (` + validSubscriptionFamilySQL + `)
    AND COALESCE(sp.posting_included, false)
AND sp.job_post_limit > 0
`
