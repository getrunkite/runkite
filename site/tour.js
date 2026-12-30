// These two short films fit in memory. A local object URL allows native
// seeking even on static hosts that return the whole MP4 for a byte range.
(function () {
  "use strict";

  function enhance(button) {
    const video = document.getElementById(button.getAttribute("aria-controls"));
    if (!video || !video.canPlayType("video/mp4")) return;
    const source = video.src;
    video.controls = false;
    button.hidden = false;
    button.addEventListener("click", async () => {
      if (button.disabled) return;
      if (video.src === source) {
        button.disabled = true;
        button.setAttribute("aria-busy", "true");
        try {
          const response = await fetch(source, { mode: "same-origin" });
          if (!response.ok) throw new Error("Video unavailable");
          const film = await response.blob();
          if (film.type === "video/mp4") video.src = URL.createObjectURL(film);
        } catch {
          // Leave the original URL for native playback on a failed fetch.
        } finally {
          button.disabled = false;
          button.removeAttribute("aria-busy");
        }
      }
      button.hidden = true;
      video.controls = true;
      video.focus({ preventScroll: true });
      try {
        await video.play();
      } catch {
        // Some browsers need a fresh gesture after the download.
        if (!video.error && video.paused) {
          video.controls = false;
          button.hidden = false;
          button.focus({ preventScroll: true });
        }
      }
    });
  }

  if (typeof fetch === "function" && typeof URL.createObjectURL === "function") {
    document.querySelectorAll(".film-play").forEach(enhance);
  }
})();
