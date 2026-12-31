"use client";

export function SignOutButton(props: React.ButtonHTMLAttributes<HTMLButtonElement>) {
  const signOut = async () => {
    await fetch("/api/session", { method: "DELETE" });
    // A full page load also drops this account's cached data.
    window.location.assign("/signin");
  };
  return <button type="button" aria-label="Sign out" onClick={signOut} {...props} />;
}
