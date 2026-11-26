"use client";

/**
 * LessonVideo — student-facing video pane. Three URL shapes:
 *  - YouTube (watch / youtu.be / embed / shorts) → IFrame API player so we
 *    can observe ENDED for the video_end completion gate and honor
 *    hideControls (controls=0).
 *  - Direct file (.mp4/.webm, incl. R2 uploads) → native <video>.
 *  - Anything else → plain iframe; no ended detection (use
 *    videoKindForUrl to fall back to a manual complete button).
 */

import { useEffect, useRef } from "react";
import { cn } from "@/lib/cn";

export type VideoKind = "youtube" | "file" | "embed";

export function videoKindForUrl(url: string): VideoKind {
  if (youtubeVideoId(url)) return "youtube";
  if (/\.(mp4|webm)(\?|#|$)/i.test(url)) return "file";
  return "embed";
}

export function youtubeVideoId(url: string): string | null {
  const m = url.match(
    /(?:youtube\.com\/(?:watch\?(?:.*&)?v=|embed\/|shorts\/)|youtu\.be\/)([A-Za-z0-9_-]{6,20})/,
  );
  return m ? m[1] : null;
}

declare global {
  interface Window {
    YT?: {
      Player: new (el: HTMLElement, opts: unknown) => { destroy: () => void };
    };
    onYouTubeIframeAPIReady?: () => void;
  }
}

let ytApiPromise: Promise<void> | null = null;
function loadYouTubeApi(): Promise<void> {
  if (window.YT?.Player) return Promise.resolve();
  if (!ytApiPromise) {
    ytApiPromise = new Promise((resolve) => {
      const prev = window.onYouTubeIframeAPIReady;
      window.onYouTubeIframeAPIReady = () => {
        prev?.();
        resolve();
      };
      const tag = document.createElement("script");
      tag.src = "https://www.youtube.com/iframe_api";
      document.head.appendChild(tag);
    });
  }
  return ytApiPromise;
}

interface LessonVideoProps {
  url: string;
  hideControls: boolean;
  onEnded: () => void;
  theater?: boolean;
}

export function LessonVideo({
  url,
  hideControls,
  onEnded,
  theater = false,
}: LessonVideoProps) {
  const kind = videoKindForUrl(url);
  const ytHostRef = useRef<HTMLDivElement | null>(null);
  const onEndedRef = useRef(onEnded);
  onEndedRef.current = onEnded;

  useEffect(() => {
    if (kind !== "youtube" || !ytHostRef.current) return;
    let player: { destroy: () => void } | null = null;
    let cancelled = false;
    const videoId = youtubeVideoId(url)!;
    void loadYouTubeApi().then(() => {
      if (cancelled || !ytHostRef.current || !window.YT) return;
      player = new window.YT.Player(ytHostRef.current, {
        videoId,
        playerVars: {
          controls: hideControls ? 0 : 1,
          disablekb: hideControls ? 1 : 0,
          rel: 0,
          modestbranding: 1,
        },
        events: {
          // 0 === YT.PlayerState.ENDED
          onStateChange: (e: { data: number }) => {
            if (e.data === 0) onEndedRef.current();
          },
        },
      });
    });
    return () => {
      cancelled = true;
      player?.destroy();
    };
  }, [kind, url, hideControls]);

  if (kind === "youtube") {
    return (
      <div
        className={cn(
          "overflow-hidden bg-black",
          theater
            ? "border-0 rounded-none"
            : "rounded-xl border border-[var(--border)]",
        )}
      >
        <div className="aspect-video w-full">
          <div ref={ytHostRef} className="h-full w-full" />
        </div>
      </div>
    );
  }

  if (kind === "file") {
    return (
      <video
        src={url}
        controls={!hideControls}
        controlsList="nodownload"
        autoPlay={hideControls}
        onEnded={() => onEndedRef.current()}
        onContextMenu={(e) => e.preventDefault()}
        className={cn(
          "aspect-video w-full bg-black",
          theater
            ? "border-0 rounded-none"
            : "rounded-xl border border-[var(--border)]",
        )}
      />
    );
  }

  return (
    <div
      className={cn(
        "overflow-hidden bg-black",
        theater
          ? "border-0 rounded-none"
          : "rounded-xl border border-[var(--border)]",
      )}
    >
      <iframe
        src={url}
        title="Video pembelajaran"
        allowFullScreen
        className="aspect-video w-full"
      />
    </div>
  );
}
