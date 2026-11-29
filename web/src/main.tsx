import { StrictMode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import "./index.css";
import App from "./App";
import { SESSION_EXPIRED, SIGNED_OUT, clearToken, loadToken, saveToken, type AuthSession } from "./api";
import { Login } from "./Login";
import { StoreProvider } from "./store";

// #/oauth?token=…&expires_in=… (or ?error=…) comes back from Google, Microsoft or GitHub.
function consumeOAuth(): { error: string } {
  const [path, query] = window.location.hash.replace(/^#\/?/, "").split("?");
  if (path !== "oauth") return { error: "" };
  const q = new URLSearchParams(query || "");
  const token = q.get("token");
  if (token) saveToken(token, Number(q.get("expires_in") || 1800));
  history.replaceState(null, "", window.location.pathname + "#/");
  return { error: q.get("error") || "" };
}
const OAUTH = consumeOAuth();

function Root() {
  const [token, setToken] = useState(loadToken);
  const [notice, setNotice] = useState(OAUTH.error);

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
    if (!window.location.hash || window.location.hash === "#/oauth") history.replaceState(null, "", "#/");
    setToken(s.access_token);
  };

  if (!token) return <Login onSignedIn={signedIn} notice={notice} />;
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
