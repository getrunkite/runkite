// The poster is also a play button. Keep native playback if enhancement fails.
(function () {
  "use strict";

  const video = document.getElementById("tour-video");
  const play = document.getElementById("tour-play");
  if (!video || !play || !video.canPlayType("video/mp4")) return;

  video.controls = false;
  play.hidden = false;
  play.addEventListener("click", () => {
    play.hidden = true;
    video.controls = true;
    video.focus({ preventScroll: true });
    video.play().catch(() => {
      // A blocked start should still offer a keyboard-accessible retry.
      if (!video.error && video.paused) {
        video.controls = false;
        play.hidden = false;
        play.focus({ preventScroll: true });
      }
    });
  });
})();
