import { useEffect, useRef, useState } from "react";
import { emptySecurityPostureRead, startSecurityPostureReader } from "./security-posture-reader";

export function useSecurityPosture() {
  const [state, setState] = useState(emptySecurityPostureRead);
  const [now, setNow] = useState(() => performance.now());
  const reader = useRef<ReturnType<typeof startSecurityPostureReader> | null>(null);
  useEffect(() => {
    reader.current = startSecurityPostureReader(setState);
    const clock = setInterval(() => setNow(performance.now()), 1000);
    return () => { reader.current?.stop(); reader.current = null; clearInterval(clock); };
  }, []);
  return { ...state, elapsedSeconds: Math.max(0, (now - state.receivedMonotonic) / 1000), refresh: () => reader.current?.refresh() };
}
