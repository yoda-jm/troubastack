import { useEffect, useState } from "react";
import { type AuthMethods, api } from "./api";

/** The ways of logging in this server takes, null until it has answered. */
export function useAuthMethods(): AuthMethods | null {
  const [methods, setMethods] = useState<AuthMethods | null>(null);
  useEffect(() => {
    let live = true;
    void api.authMethods().then((m) => live && setMethods(m));
    return () => {
      live = false;
    };
  }, []);
  return methods;
}
