import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, afterEach, it, expect, vi } from "vitest";
import App from "../src/App";
import { setSession } from "../src/api";

const settingsResponse = {
  revision: 3,
  config: {
    registration: {
      tn_account: { enabled: true, email_required: false, email_verification_required: false },
      google: { enabled: false },
      zalo: { enabled: true },
      guest: { enabled: true },
    },
    login: {
      tn_account: { enabled: true, identifier: "username_or_email" },
      google: { enabled: false },
      zalo: { enabled: true },
    },
    email: { verification_expiry_minutes: 1440, max_resend_per_hour: 3 },
  },
  email_delivery: { configured: false, state: "not_configured" },
};

let savedBody: unknown;

beforeEach(() => {
  setSession({
    access_token: "TEST_ACCESS",
    refresh_token: "TEST_REFRESH",
    expires_in: 3600,
    user: { id: "test-admin", name: "Test admin", role: "admin" },
    device: null,
  });
  window.location.hash = "/auth-settings";
  savedBody = null;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, options?: RequestInit) => {
      const method = options?.method ?? "GET";
      if (path === "/v1/admin/settings/auth" && method === "GET") {
        return Response.json(settingsResponse);
      }
      if (path === "/v1/admin/settings/auth" && method === "PUT") {
        savedBody = JSON.parse(String(options?.body));
        return Response.json({ ...settingsResponse, revision: 4 });
      }
      return Response.json({ error: { code: "NOT_FOUND", message: "not found" } }, { status: 404 });
    }),
  );
});
afterEach(() => {
  setSession(null);
  vi.unstubAllGlobals();
});

it("loads the auth configuration and shows independent registration and login switches", async () => {
  render(<App />);
  await waitFor(() => expect(screen.getByTestId("register-tn_account")).toBeChecked());
  expect(screen.getByTestId("register-google")).not.toBeChecked();
  expect(screen.getByTestId("register-zalo")).toBeChecked();
  expect(screen.getByTestId("register-guest")).toBeChecked();
  expect(screen.getByTestId("login-tn_account")).toBeChecked();
  expect(screen.getByTestId("login-google")).not.toBeChecked();
  expect(screen.getByTestId("login-zalo")).toBeChecked();
  // The honest delivery readiness is shown while no provider is configured.
  expect(screen.getByText(/Chưa cấu hình nhà cung cấp email/)).toBeTruthy();
});

it("saves only through PUT with the current revision and the edited config", async () => {
  render(<App />);
  await waitFor(() => expect(screen.getByTestId("register-google")).not.toBeChecked());
  const save = screen.getByTestId("auth-save") as HTMLButtonElement;
  expect(save.disabled).toBe(true);
  await userEvent.click(screen.getByTestId("register-google"));
  expect(save.disabled).toBe(false);
  await userEvent.click(save);
  await waitFor(() => expect(savedBody).not.toBeNull());
  const body = savedBody as { revision: number; config: { registration: { google: { enabled: boolean } } } };
  expect(body.revision).toBe(3);
  expect(body.config.registration.google.enabled).toBe(true);
});

it("keeps the login identifier configurable", async () => {
  render(<App />);
  await waitFor(() => expect(screen.getByTestId("login-identifier")).toBeTruthy());
  const select = screen.getByTestId("login-identifier") as HTMLSelectElement;
  expect(select.value).toBe("username_or_email");
  await userEvent.selectOptions(select, "email");
  const save = screen.getByTestId("auth-save") as HTMLButtonElement;
  await userEvent.click(save);
  await waitFor(() => expect(savedBody).not.toBeNull());
  const body = savedBody as { config: { login: { tn_account: { identifier: string } } } };
  expect(body.config.login.tn_account.identifier).toBe("email");
});
