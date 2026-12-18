// Consume the tab-local switch before Halyard reads the initial route.
// Only a bare "/" starts at the configured home page.
export function inspectorEnabled(): boolean {
  const url = new URL(location.href);
  const flag = url.searchParams.get("inspect");
  if (flag !== null) {
    if (flag === "0") sessionStorage.removeItem("halyard-inspect");
    else sessionStorage.setItem("halyard-inspect", "1");
    url.searchParams.delete("inspect");
    history.replaceState(history.state, "", url.href);
  }
  return sessionStorage.getItem("halyard-inspect") === "1";
}
