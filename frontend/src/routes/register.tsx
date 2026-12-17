import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { useEffect, useRef, useState } from "react";
import { ArrowRight, Briefcase, Building2, CheckCircle2, Eye, EyeOff, Loader2, Lock, Mail, Sparkles, User } from "lucide-react";
import { Logo } from "@/components/jobira/logo";
import { ThemeButton } from "@/components/jobira/shell";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useAuth } from "@/lib/auth-context";
import { ApiError, companiesApi, type AccountFamily } from "@/lib/api";
import { HIRING_FAMILIES, WORKING_FAMILIES, WORKSPACE_WORDS, workspaceTypeFor } from "@/lib/account-families";
import { portalPathForRole } from "@/lib/route-guards";

export const Route = createFileRoute("/register")({
  head: () => ({
    meta: [
      { title: "Sign Up | Jobira" },
      { name: "description", content: "Create your Jobira account to hire trusted professionals or discover flexible work." },
      { property: "og:title", content: "Sign Up | Jobira" },
    ],
  }),
  component: RegisterPage,
});

function RegisterPage() {
  const navigate = useNavigate();
  const { register, isAuthenticated, user, isLoading: authLoading } = useAuth();

  const [accountType, setAccountType] = useState<"client" | "cleaner">("client");
  const [hiringFor, setHiringFor] = useState<AccountFamily>("household");
  const [workingAs, setWorkingAs] = useState<AccountFamily>("solo");
  const [workspaceName, setWorkspaceName] = useState("");
  const [fullName, setFullName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);
  // While this form is signing someone up it decides where they go next.
  const signingUp = useRef(false);

  const family = accountType === "cleaner" ? workingAs : hiringFor;
  const workspaceType = workspaceTypeFor(family);
  const words = workspaceType ? WORKSPACE_WORDS[workspaceType] : null;

  useEffect(() => {
    if (isAuthenticated && user && !signingUp.current) {
      void navigate({ to: portalPathForRole(user.role) });
    }
  }, [isAuthenticated, user, navigate]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);

    if (!fullName.trim() || !email.trim() || !password || (words && !workspaceName.trim())) {
      setError("Please fill in all required fields.");
      return;
    }

    if (password.length < 8) {
      setError("Password must be at least 8 characters long.");
      return;
    }

    if (password !== confirmPassword) {
      setError("Passwords do not match.");
      return;
    }

    setIsSubmitting(true);
    signingUp.current = true;
    try {
      const response = await register({
        full_name: fullName.trim(),
        email: email.trim(),
        password,
        account_family: family,
      });

      const portal = portalPathForRole(response.user.role);

      if (workspaceType) {
        try {
          await companiesApi.create({ name: workspaceName.trim(), description: "", account_type: workspaceType });
        } catch {
          // The account exists, so carry on: that page asks for the name again.
          void navigate({ to: portal === "/cleaner" ? "/cleaner/team" : "/client/company" });
          return;
        }
      }

      void navigate({ to: portal });
    } catch (err: unknown) {
      signingUp.current = false;
      if (err instanceof ApiError) {
        if (err.status === 409) {
          setError("An account with this email address already exists. Please log in instead.");
        } else {
          setError(err.message || "Failed to create account. Please check your details.");
        }
      } else if (err instanceof Error) {
        setError(err.message);
      } else {
        setError("Failed to create account. Please check your connection.");
      }
    } finally {
      setIsSubmitting(false);
    }
  };

  return (
    <main className="relative min-h-screen overflow-hidden bg-background">
      {/* Background ambient gradient arcs */}
      <div className="pointer-events-none absolute inset-0 overflow-hidden">
        <div className="absolute -top-40 -left-40 h-96 w-96 rounded-full bg-brand-leaf/10 blur-3xl" />
        <div className="absolute -bottom-40 -right-40 h-96 w-96 rounded-full bg-brand-blue/10 blur-3xl" />
      </div>

      <header className="page-wrap relative z-10 flex h-20 items-center justify-between">
        <Logo />
        <div className="flex items-center gap-3">
          <ThemeButton />
          <Button variant="ghost" asChild>
            <Link to="/">Back to Home</Link>
          </Button>
        </div>
      </header>

      <div className="relative z-10 flex min-h-[calc(100vh-80px)] items-center justify-center px-4 py-12">
        <div className="w-full max-w-lg">
          <div className="dashboard-card border border-border bg-card/95 p-8 shadow-xl backdrop-blur-sm sm:p-10">
            <div className="text-center">
              <p className="section-kicker">Join Jobira</p>
              <h1 className="mt-2 font-display text-3xl font-semibold tracking-tight">
                Create your account
              </h1>
              <p className="mt-2 text-sm text-muted-foreground">
                Start hiring trusted professionals or discover quality local work.
              </p>
            </div>

            {/* Account Type Selector */}
            <div className="mt-6 grid grid-cols-2 gap-3">
              <button
                type="button"
                onClick={() => setAccountType("client")}
                className={`flex flex-col items-center gap-2 rounded-lg border p-4 text-center transition-all ${
                  accountType === "client"
                    ? "border-primary bg-primary/5 text-foreground shadow-sm ring-1 ring-primary"
                    : "border-border bg-card text-muted-foreground hover:border-primary/50"
                }`}
              >
                <div className="flex h-10 w-10 items-center justify-center rounded-full bg-soft-green text-brand-leaf">
                  <Briefcase className="h-5 w-5" />
                </div>
                <div>
                  <strong className="block text-sm font-semibold">I want to hire</strong>
                  <span className="text-[0.7rem] text-muted-foreground">Post jobs & book professionals</span>
                </div>
              </button>

              <button
                type="button"
                onClick={() => setAccountType("cleaner")}
                className={`flex flex-col items-center gap-2 rounded-lg border p-4 text-center transition-all ${
                  accountType === "cleaner"
                    ? "border-primary bg-primary/5 text-foreground shadow-sm ring-1 ring-primary"
                    : "border-border bg-card text-muted-foreground hover:border-primary/50"
                }`}
              >
                <div className="flex h-10 w-10 items-center justify-center rounded-full bg-soft-green text-brand-leaf">
                  <Sparkles className="h-5 w-5" />
                </div>
                <div>
                  <strong className="block text-sm font-semibold">I want to work</strong>
                  <span className="text-[0.7rem] text-muted-foreground">Find clients & grow earnings</span>
                </div>
              </button>
            </div>

            {accountType === "client" ? (
              <FamilyChoice legend="Who are you hiring for?" name="hiring-for" options={HIRING_FAMILIES} value={hiringFor} onChange={setHiringFor} />
            ) : (
              <FamilyChoice legend="How do you work?" name="working-as" options={WORKING_FAMILIES} value={workingAs} onChange={setWorkingAs} />
            )}
            <p className="mt-2 text-[0.7rem] text-muted-foreground">This can&apos;t be changed later, so pick the one that fits you best.</p>

            {error && (
              <div
                role="alert"
                className="mt-6 rounded-md border border-destructive/30 bg-destructive/10 p-3 text-sm text-destructive"
              >
                {error}
              </div>
            )}

            <form onSubmit={handleSubmit} className="mt-6 space-y-4">
              {words && (
                <div>
                  <Label htmlFor="register-workspace" className="text-xs font-semibold">
                    {words.nameLabel}
                  </Label>
                  <div className="relative mt-1.5">
                    <Building2 className="absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" />
                    <Input
                      id="register-workspace"
                      type="text"
                      required
                      maxLength={200}
                      autoComplete="organization"
                      value={workspaceName}
                      onChange={(e) => setWorkspaceName(e.target.value)}
                      placeholder={words.namePlaceholder}
                      className="pl-9"
                      disabled={isSubmitting || authLoading}
                    />
                  </div>
                  <p className="mt-1 text-[0.7rem] text-muted-foreground">
                    You&apos;ll manage the {words.noun} from this account{workspaceType === "recruiter" ? "." : " and can add people once you're in."}
                  </p>
                </div>
              )}

              <div>
                <Label htmlFor="register-name" className="text-xs font-semibold">
                  {words ? "Your full name" : "Full name"}
                </Label>
                <div className="relative mt-1.5">
                  <User className="absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" />
                  <Input
                    id="register-name"
                    type="text"
                    required
                    autoComplete="name"
                    value={fullName}
                    onChange={(e) => setFullName(e.target.value)}
                    placeholder="e.g. Sarah Morgan"
                    className="pl-9"
                    disabled={isSubmitting || authLoading}
                  />
                </div>
              </div>

              <div>
                <Label htmlFor="register-email" className="text-xs font-semibold">
                  Email address
                </Label>
                <div className="relative mt-1.5">
                  <Mail className="absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" />
                  <Input
                    id="register-email"
                    type="email"
                    required
                    autoComplete="email"
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    placeholder="name@example.com"
                    className="pl-9"
                    disabled={isSubmitting || authLoading}
                  />
                </div>
              </div>

              <div className="grid gap-4 sm:grid-cols-2">
                <div>
                  <Label htmlFor="register-password" className="text-xs font-semibold">
                    Password
                  </Label>
                  <div className="relative mt-1.5">
                    <Lock className="absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" />
                    <Input
                      id="register-password"
                      type={showPassword ? "text" : "password"}
                      required
                      autoComplete="new-password"
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      placeholder="Min. 8 chars"
                      className="pl-9 pr-9"
                      disabled={isSubmitting || authLoading}
                    />
                    <button
                      type="button"
                      onClick={() => setShowPassword(!showPassword)}
                      className="absolute right-2.5 top-2.5 text-muted-foreground hover:text-foreground"
                      aria-label={showPassword ? "Hide password" : "Show password"}
                    >
                      {showPassword ? (
                        <EyeOff className="h-4 w-4" />
                      ) : (
                        <Eye className="h-4 w-4" />
                      )}
                    </button>
                  </div>
                </div>

                <div>
                  <Label htmlFor="register-confirm" className="text-xs font-semibold">
                    Confirm password
                  </Label>
                  <div className="relative mt-1.5">
                    <Lock className="absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" />
                    <Input
                      id="register-confirm"
                      type={showPassword ? "text" : "password"}
                      required
                      autoComplete="new-password"
                      value={confirmPassword}
                      onChange={(e) => setConfirmPassword(e.target.value)}
                      placeholder="Repeat password"
                      className="pl-9"
                      disabled={isSubmitting || authLoading}
                    />
                  </div>
                </div>
              </div>

              <div className="pt-2 text-xs text-muted-foreground">
                <p className="flex items-center gap-1.5">
                  <CheckCircle2 className="h-3.5 w-3.5 text-brand-leaf" /> By registering, you agree to Jobira&apos;s Terms and Privacy Policy.
                </p>
              </div>

              <Button
                type="submit"
                className="mt-6 w-full"
                size="lg"
                disabled={isSubmitting || authLoading}
              >
                {isSubmitting ? (
                  <>
                    <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                    Creating account...
                  </>
                ) : (
                  <>
                    Create Account <ArrowRight className="ml-1 h-4 w-4" />
                  </>
                )}
              </Button>
            </form>

            <div className="mt-8 border-t border-border pt-6 text-center text-xs text-muted-foreground">
              Already have an account?{" "}
              <Link
                to="/login"
                className="font-semibold text-foreground underline-offset-4 hover:underline"
              >
                Log in
              </Link>
            </div>
          </div>
        </div>
      </div>
    </main>
  );
}

function FamilyChoice({
  legend,
  name,
  options,
  value,
  onChange,
}: {
  legend: string;
  name: string;
  options: typeof HIRING_FAMILIES;
  value: AccountFamily;
  onChange: (value: AccountFamily) => void;
}) {
  return (
    <fieldset className="mt-4">
      <legend className="text-xs font-semibold">{legend}</legend>
      <div className="mt-1.5 grid gap-2 sm:grid-cols-2">
        {options.map((option) => (
          <label
            key={option.value}
            className={`flex cursor-pointer flex-col rounded-lg border p-3 text-left text-xs font-semibold focus-within:ring-2 focus-within:ring-ring ${
              value === option.value ? "border-primary bg-primary/5" : "border-border text-muted-foreground hover:border-primary/50"
            }`}
          >
            <input type="radio" name={name} className="sr-only" checked={value === option.value} onChange={() => onChange(option.value)} />
            {option.label}
            <span className="mt-0.5 text-[0.7rem] font-normal text-muted-foreground">{option.hint}</span>
          </label>
        ))}
      </div>
    </fieldset>
  );
}
