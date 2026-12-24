/** A server that takes no password and cannot send emails (T216). Nobody new gets in without its administrator. */
export function NoLogin() {
  return (
    <p className="card" data-testid="no-login">
      This server cannot send emails right now, so nobody can log in or register. Ask the person who runs it for a login
      link.
    </p>
  );
}
