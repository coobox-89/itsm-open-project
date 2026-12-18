import { StrictMode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import "./index.css";
import App from "./App";
import { SESSION_EXPIRED, SIGNED_OUT, clearToken, loadToken, saveToken, type AuthSession } from "./api";
import { Login } from "./Login";
import { PublicApproval } from "./Approvals";
import { StoreProvider } from "./store";

// #/oauth?token=…&expires_in=… (or ?error=…) comes back from Google, Microsoft or GitHub.
// With the two-step verification on, ?mfa=… asks for the code of the app first.
function consumeOAuth(): { error: string; mfa: string } {
  const [path, query] = window.location.hash.replace(/^#\/?/, "").split("?");
  if (path !== "oauth") return { error: "", mfa: "" };
  const q = new URLSearchParams(query || "");
  const token = q.get("token");
  if (token) saveToken(token, Number(q.get("expires_in") || 1800));
  history.replaceState(null, "", window.location.pathname + "#/");
  return { error: q.get("error") || "", mfa: q.get("mfa") || "" };
}
const OAUTH = consumeOAuth();

function Root() {
  const [token, setToken] = useState(loadToken);
  const [notice, setNotice] = useState(OAUTH.error);
  const [hash, setHash] = useState(window.location.hash);
  useEffect(() => {
    const on = () => setHash(window.location.hash);
    window.addEventListener("hashchange", on);
    return () => window.removeEventListener("hashchange", on);
  }, []);

  useEffect(() => {
    const expired = () => {
      setToken("");
      setNotice("La sessione è scaduta: accedi di nuovo.");
    };
    const out = () => {
      clearToken();
      setToken("");
      setNotice("");
    };
    window.addEventListener(SESSION_EXPIRED, expired);
    window.addEventListener(SIGNED_OUT, out);
    return () => {
      window.removeEventListener(SESSION_EXPIRED, expired);
      window.removeEventListener(SIGNED_OUT, out);
    };
  }, []);

  const signedIn = (s: AuthSession) => {
    saveToken(s.access_token, s.expires_in);
    setNotice("");
    if (!window.location.hash || window.location.hash === "#/oauth" || window.location.hash.startsWith("#/password/")) history.replaceState(null, "", "#/");
    setHash(window.location.hash);
    setToken(s.access_token);
  };

  // The approver opens the email link without signing in.
  const approval = hash.match(/^#\/approvazione\/([^/?]+)/);
  if (approval) return <PublicApproval token={decodeURIComponent(approval[1]!)} />;
  // An invite or a password reset opens the form to choose the password.
  const password = hash.match(/^#\/password\/([^/?]+)/);
  if (password) return <Login key={password[1]} onSignedIn={signedIn} notice="" passwordToken={decodeURIComponent(password[1]!)} />;
  if (!token) return <Login onSignedIn={signedIn} notice={notice} mfaToken={OAUTH.mfa} />;
  return (
    <StoreProvider key={token}>
      <App onSwitched={signedIn} />
    </StoreProvider>
  );
}

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <Root />
  </StrictMode>,
);
