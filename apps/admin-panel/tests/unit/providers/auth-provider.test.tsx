import { ApiContext } from "@contexts/api-context";
import type { ApiContextValue } from "@dto/api/api";
import type { AuthMeDTO } from "@dto/auth/auth";
import type { ApiRequestBuilder } from "@helpers/api-request-builder";
import { useAuth } from "@hooks/useAuth";
import { LanguageProvider } from "@lite-nas/language";
import { AuthProvider } from "@providers/AuthProvider";
import { AuthRouteGuard } from "@routes/AuthRouteGuard";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { type PropsWithChildren, type ReactElement, useState } from "react";
import { MemoryRouter, Route, Routes } from "react-router-dom";

describe("AuthProvider initialization", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  test("loads current user state once during initialization", async () => {
    renderWithApi(<AuthConsumer />, responseWithJson(200, { data: authenticatedMe }));

    await waitFor(() => {
      expect(screen.getByTestId("auth-state")).toHaveTextContent("ready:yes:admin");
    });
  });

  test("resets auth state when current user loading fails", async () => {
    renderWithApi(<AuthConsumer />, responseWithStatus(500));

    await waitFor(() => {
      expect(screen.getByTestId("auth-state")).toHaveTextContent("ready:no:anonymous");
    });
  });

  test("rejects malformed current-user data during initialization", async () => {
    renderWithApi(<AuthConsumer />, responseWithJson(200, { data: { authenticated: true } }));
    await waitFor(() =>
      expect(screen.getByTestId("auth-state")).toHaveTextContent("ready:no:anonymous"),
    );
  });

  test("clears an authenticated session after protected request renewal fails", async () => {
    renderWithApi(<AuthConsumer />, responseWithJson(200, { data: authenticatedMe }));
    await screen.findByText("ready:yes:admin");
    fireEvent(window, new Event("lite-nas-admin-session-expired"));
    expect(screen.getByTestId("auth-state")).toHaveTextContent("ready:no:anonymous");
  });
});

// biome-ignore lint/complexity/noExcessiveLinesPerFunction: the command cases share one provider fixture and cleanup.
describe("AuthProvider commands", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  test("logs in with raw fetch and reloads current user state", async () => {
    const fetchMock = vi.fn().mockResolvedValueOnce(
      responseWithJson(200, {
        data: {
          authenticated: true,
          user: { id: "admin-id" },
        },
      }),
    );
    vi.stubGlobal("fetch", fetchMock);

    renderWithApi(
      <AuthConsumer />,
      responseWithStatus(401),
      responseWithJson(200, { data: authenticatedMe }),
    );
    await screen.findByText("ready:no:anonymous");
    fireEvent.click(screen.getByRole("button", { name: "Login" }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith("/api/auth/login?redirect_to=%2Fsystem", {
        body: JSON.stringify({ login: "admin", password: "passw" }),
        credentials: "include",
        headers: expect.any(Headers),
        method: "POST",
      });
    });
    await waitFor(() => {
      expect(screen.getByTestId("auth-state")).toHaveTextContent("ready:yes:admin");
    });
  });

  test("logs out with raw fetch and clears auth state", async () => {
    const fetchMock = vi.fn().mockResolvedValueOnce(responseWithStatus(204));
    vi.stubGlobal("fetch", fetchMock);

    renderWithApi(<AuthConsumer />, responseWithJson(200, { data: authenticatedMe }));
    await screen.findByText("ready:yes:admin");
    fireEvent.click(screen.getByRole("button", { name: "Logout" }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith("/api/auth/logout", {
        body: JSON.stringify({}),
        credentials: "include",
        headers: expect.any(Headers),
        method: "POST",
      });
    });
    await waitFor(() => {
      expect(screen.getByTestId("auth-state")).toHaveTextContent("ready:no:anonymous");
    });
  });

  test("failed current-user reload keeps login unsuccessful", async () => {
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(
          responseWithJson(200, { data: { authenticated: true, user: { id: "admin-id" } } }),
        ),
    );
    renderWithApi(<AuthConsumer />, responseWithStatus(401), responseWithStatus(401));
    await screen.findByText("ready:no:anonymous");
    fireEvent.click(screen.getByRole("button", { name: "Login" }));
    await waitFor(() => expect(screen.getByTestId("login-status")).toHaveTextContent("failed"));
  });

  test("failed logout keeps the authenticated session visible", async () => {
    const fetchMock = vi.fn().mockResolvedValueOnce(responseWithStatus(503));
    vi.stubGlobal("fetch", fetchMock);
    renderWithApi(<AuthConsumer />, responseWithJson(200, { data: authenticatedMe }));
    await screen.findByText("ready:yes:admin");
    fireEvent.click(screen.getByRole("button", { name: "Logout" }));
    await waitFor(() => expect(fetchMock).toHaveBeenCalledOnce());
    expect(screen.getByTestId("auth-state")).toHaveTextContent("ready:yes:admin");
  });
});

describe("Admin MFA sign-in", () => {
  afterEach(() => vi.unstubAllGlobals());

  test("opens the requested page after MFA and session confirmation", async () => {
    await submitMFALogin(completedLogin, responseWithJson(200, { data: authenticatedMe }));

    expect(await screen.findByText("System page")).toBeInTheDocument();
  });

  test("returns to the credential form when the gateway rejects the code request", async () => {
    await submitMFALogin(() => responseWithStatus(503), responseWithStatus(401));

    expect(await screen.findByTestId("login-form")).toBeInTheDocument();
  });

  test("reports a sign-in failure when the completed MFA response has no usable session", async () => {
    await submitMFALogin(completedLogin, responseWithStatus(401));

    expect(await screen.findByText("Verification failed. Sign in again.")).toBeInTheDocument();
  });
});

/** Delivers a login success response from the gateway's conversation endpoint. */
const completedLogin = (): Response =>
  responseWithJson(200, { data: { authenticated: true, user: { id: "admin-id" } } });

/** Signs in through the admin form and submits the gateway's OTP prompt. */
const submitMFALogin = async (reply: () => Response, currentSession: Response): Promise<void> => {
  vi.stubGlobal(
    "fetch",
    vi
      .fn()
      .mockResolvedValueOnce(
        responseWithJson(200, {
          data: {
            authenticated: false,
            status: "mfa_required",
            user: { id: "" },
            conversation: {
              id: "pending-login",
              sequence: 1,
              prompt: "LiteNAS verification code:",
              secret: true,
              otp: true,
              expires_at: "2030-01-01T00:00:00Z",
            },
          },
        }),
      )
      .mockImplementationOnce(async () => reply()),
  );
  renderWithApi(
    <LanguageProvider>
      <MemoryRouter initialEntries={["/login?redirect_to=%2Fsystem"]}>
        <Routes>
          <Route element={<AuthRouteGuard />}>
            <Route path="/login" />
            <Route element={<span>System page</span>} path="/system" />
          </Route>
        </Routes>
      </MemoryRouter>
    </LanguageProvider>,
    responseWithStatus(401),
    currentSession,
  );
  fireEvent.change(await screen.findByLabelText(/Login/i), { target: { value: "admin" } });
  fireEvent.change(screen.getByLabelText(/Password/i), { target: { value: "passw" } });
  fireEvent.click(screen.getByTestId("login-submit-button"));
  const otp = await screen.findByRole("textbox", { name: /verification code/i });
  fireEvent.change(otp, { target: { value: "012345" } });
  fireEvent.click(screen.getByTestId("pam-prompt-submit"));
};

/**
 * Consumer used to exercise AuthProvider through the public hook contract.
 */
const AuthConsumer = (): ReactElement => {
  const { isAuthInited, isAuthenticated, login, logout, me } = useAuth();
  const [loginStatus, setLoginStatus] = useState("idle");

  return (
    <>
      <span data-testid="auth-state">
        {isAuthInited ? "ready" : "loading"}:{isAuthenticated ? "yes" : "no"}:
        {me?.user.login ?? "anonymous"}
      </span>
      <button
        onClick={() => {
          void login("admin", "passw", "/system").then((response) =>
            setLoginStatus(response.ok ? "ok" : "failed"),
          );
        }}
        type="button"
      >
        Login
      </button>
      <span data-testid="login-status">{loginStatus}</span>
      <button
        onClick={() => {
          void logout();
        }}
        type="button"
      >
        Logout
      </button>
    </>
  );
};

/**
 * Renders AuthProvider with a fake app API provider for `/api/auth/me`.
 */
const renderWithApi = (component: ReactElement, ...responses: Response[]) => {
  return render(<ApiProviderStub responses={responses}>{component}</ApiProviderStub>);
};

/**
 * Minimal API provider stub that serves queued `get(...).execute()` responses.
 */
const ApiProviderStub = ({ children, responses }: PropsWithChildren<{ responses: Response[] }>) => {
  const queuedResponses = [...responses];
  const api: ApiContextValue = {
    delete: createUnsupportedApiBuilder,
    get: () => createApiBuilderStub(queuedResponses.shift() ?? responseWithStatus(500)),
    post: createUnsupportedApiBuilder,
    put: createUnsupportedApiBuilder,
  };

  return (
    <ApiContext.Provider value={api}>
      <AuthProvider>{children}</AuthProvider>
    </ApiContext.Provider>
  );
};

/**
 * Creates an API request builder stub for AuthProvider's current-user loader.
 */
const createApiBuilderStub = (response: Response): ApiRequestBuilder => {
  return {
    execute: async () => response,
  } as unknown as ApiRequestBuilder;
};

/**
 * Fails tests that accidentally call an unsupported fake API method.
 */
const createUnsupportedApiBuilder = (): ApiRequestBuilder => {
  throw new Error("Unsupported API method in AuthProvider test.");
};

/**
 * Authenticated current-user fixture returned by `/api/auth/me`.
 */
const authenticatedMe: AuthMeDTO = {
  authenticated: true,
  auth_type: "password",
  roles: ["admin"],
  scopes: ["admin"],
  user: {
    id: "admin-id",
    login: "admin",
  },
};

/**
 * Creates a minimal response with a JSON body.
 */
const responseWithJson = (status: number, body: unknown): Response => {
  return new Response(JSON.stringify(body), {
    headers: { "Content-Type": "application/json" },
    status,
  });
};

/**
 * Creates a minimal response with the supplied status.
 */
const responseWithStatus = (status: number): Response => {
  return new Response(null, { status });
};
