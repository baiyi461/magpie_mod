// Normal restart never asks for a newer release. A browser can reload as soon
// as the replacement process answers; the native window reopens on its own.
window.restartSelf = async function (row, button) {
  if (button.disabled) return;
  const status = row.querySelector(".sub");
  button.disabled = true;
  button.classList.add("busy");
  status.hidden = false;
  status.textContent = t("Restarting…");
  try {
    const before = web ? (await api("restart")).run : null;
    await api("restart", mode === "window" ? { view } : {});
    if (!before) return;
    for (let i = 0; i < 180 && row.isConnected; i++) {
      await new Promise((resolve) => setTimeout(resolve, 1000));
      const next = await fetch("api/restart", { cache: "no-store" }).then((r) => r.ok ? r.json() : null).catch(() => null);
      if (next?.run && next.run !== before) return location.reload();
    }
    status.textContent = t("Couldn't restart magpie");
  } catch (err) {
    status.textContent = t("Couldn't restart magpie") + (err.message ? " · " + err.message : "");
  }
  button.disabled = false;
  button.classList.remove("busy");
};
