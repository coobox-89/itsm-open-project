/** Navigate to an in-app route. Going to the current route again still refreshes the page. */
export const go = (hash: string) => {
  const target = "#" + hash.replace(/^#/, "");
  if (window.location.hash === target) window.dispatchEvent(new HashChangeEvent("hashchange"));
  else window.location.hash = target;
};
