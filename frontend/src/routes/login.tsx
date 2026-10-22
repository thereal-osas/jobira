import { createFileRoute, Link, useNavigate } from "@tanstack/react-router";
import { useState, useEffect } from "react";
import { ArrowRight, Eye, EyeOff, Loader2, Lock, Mail } from "lucide-react";
import { Logo } from "@/components/jobira/logo";
import { ThemeButton } from "@/components/jobira/shell";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useAuth } from "@/lib/auth-context";
import { ApiError } from "@/lib/api";

export const Route = createFileRoute("/login")({
  head: () => ({
    meta: [
      { title: "Log In | Jobira" },
      { name: "description", content: "Sign in to your Jobira account to manage jobs, bookings, and opportunities." },
      { property: "og:title", content: "Log In | Jobira" },
    ],
  }),
  component: LoginPage,
});

function LoginPage() {
  const navigate = useNavigate();
  const { login, isAuthenticated, user, isLoading: authLoading } = useAuth();

  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);

  useEffect(() => {
    if (isAuthenticated && user) {
      if (user.role === "admin") {
        void navigate({ to: "/admin" });
      } else if (user.role === "cleaner") {
        void navigate({ to: "/cleaner" });
      } else {
        void navigate({ to: "/client" });
      }
    }
  }, [isAuthenticated, user, navigate]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);

    if (!email || !password) {
      setError("Please fill in both your email and password.");
      return;
    }

    setIsSubmitting(true);
    try {
      const response = await login({ email, password });
      if (response.user.role === "admin") {
        void navigate({ to: "/admin" });
      } else if (response.user.role === "cleaner") {
        void navigate({ to: "/cleaner" });
      } else {
        void navigate({ to: "/client" });
      }
    } catch (err: unknown) {
      if (err instanceof ApiError) {
        setError(err.message || "Invalid email or password.");
      } else if (err instanceof Error) {
        setError(err.message);
      } else {
        setError("Failed to connect to the authentication service. Please check your connection.");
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
        <div className="w-full max-w-md">
          <div className="dashboard-card border border-border bg-card/95 p-8 shadow-xl backdrop-blur-sm sm:p-10">
            <div className="text-center">
              <p className="section-kicker">Welcome back</p>
              <h1 className="mt-2 font-display text-3xl font-semibold tracking-tight">
                Log in to Jobira
              </h1>
              <p className="mt-2 text-sm text-muted-foreground">
                Access your bookings, opportunities, and team in one place.
              </p>
            </div>

            {error && (
              <div
                role="alert"
                className="mt-6 rounded-md border border-destructive/30 bg-destructive/10 p-3 text-sm text-destructive"
              >
                {error}
              </div>
            )}

            <form onSubmit={handleSubmit} className="mt-6 space-y-4">
              <div>
                <Label htmlFor="login-email" className="text-xs font-semibold">
                  Email address
                </Label>
                <div className="relative mt-1.5">
                  <Mail className="absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" />
                  <Input
                    id="login-email"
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

              <div>
                <div className="flex items-center justify-between">
                  <Label htmlFor="login-password" className="text-xs font-semibold">
                    Password
                  </Label>
                  <Link
                    to="/coming-soon"
                    className="text-xs font-medium text-muted-foreground hover:text-foreground"
                  >
                    Forgot password?
                  </Link>
                </div>
                <div className="relative mt-1.5">
                  <Lock className="absolute left-3 top-2.5 h-4 w-4 text-muted-foreground" />
                  <Input
                    id="login-password"
                    type={showPassword ? "text" : "password"}
                    required
                    autoComplete="current-password"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    placeholder="Enter your password"
                    className="pl-9 pr-10"
                    disabled={isSubmitting || authLoading}
                  />
                  <button
                    type="button"
                    onClick={() => setShowPassword(!showPassword)}
                    className="absolute right-3 top-2.5 text-muted-foreground hover:text-foreground"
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

              <Button
                type="submit"
                className="mt-6 w-full"
                size="lg"
                disabled={isSubmitting || authLoading}
              >
                {isSubmitting ? (
                  <>
                    <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                    Signing in...
                  </>
                ) : (
                  <>
                    Sign In <ArrowRight className="ml-1 h-4 w-4" />
                  </>
                )}
              </Button>
            </form>

            <div className="mt-8 border-t border-border pt-6 text-center text-xs text-muted-foreground">
              Don&apos;t have an account yet?{" "}
              <Link
                to="/register"
                className="font-semibold text-foreground underline-offset-4 hover:underline"
              >
                Create an account
              </Link>
            </div>
          </div>
        </div>
      </div>
    </main>
  );
}
