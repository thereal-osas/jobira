import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { authApi, getStoredToken, getStoredUser, setOnUnauthorized, type LoginRequest, type RegisterRequest, type UserPayload } from "@/lib/api";
import { AuthContext, type AuthContextType } from "@/lib/auth-context";

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<UserPayload | null>(() => getStoredUser());
  const [token, setToken] = useState<string | null>(() => getStoredToken());
  // Only wait for /user/me when there is a session to check.
  const [isLoading, setIsLoading] = useState<boolean>(() => Boolean(getStoredToken()));

  const logout = useCallback(() => {
    authApi.logout();
    setUser(null);
    setToken(null);
  }, []);

  const refreshUser = useCallback(async () => {
    const currentToken = getStoredToken();
    if (!currentToken) {
      logout();
      setIsLoading(false);
      return;
    }

    try {
      setUser(await authApi.getCurrentUser());
      setToken(currentToken);
    } catch {
      // The token expired or the account was suspended.
      logout();
    } finally {
      setIsLoading(false);
    }
  }, [logout]);

  useEffect(() => {
    setOnUnauthorized(logout);

    if (!getStoredToken()) return;

    let cancelled = false;
    authApi
      .getCurrentUser()
      .then((currentUser) => {
        if (!cancelled) setUser(currentUser);
      })
      .catch(() => {
        if (!cancelled) logout();
      })
      .finally(() => {
        if (!cancelled) setIsLoading(false);
      });

    return () => {
      cancelled = true;
    };
  }, [logout]);

  const value = useMemo<AuthContextType>(
    () => ({
      user,
      token,
      isAuthenticated: Boolean(token && user),
      isLoading,
      login: async (credentials: LoginRequest) => {
        setIsLoading(true);
        try {
          const response = await authApi.login(credentials);
          setUser(response.user);
          setToken(response.token);
          return response;
        } finally {
          setIsLoading(false);
        }
      },
      register: async (credentials: RegisterRequest) => {
        setIsLoading(true);
        try {
          const response = await authApi.register(credentials);
          setUser(response.user);
          setToken(response.token);
          return response;
        } finally {
          setIsLoading(false);
        }
      },
      logout,
      refreshUser,
    }),
    [user, token, isLoading, logout, refreshUser],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}
