import { useEffect, useRef, useState } from "react";
import { apiCall } from "../api";

export function useActivityGame<T>(
  instance: string,
  myId: string,
  joinPath: string,
  statePath: string,
  joinBody: unknown,
  initial: T,
) {
  const [gs, setGs] = useState<T | null>(null);
  const [err, setErr] = useState("");
  const seq = useRef(0);
  const srvSeq = useRef(-1);
  const ctrl = useRef<AbortController | null>(null);

  const apply = (s: T) => {
    const q = (s as any)?.seq;
    if (typeof q === "number") {
      if (q <= srvSeq.current) return;
      srvSeq.current = q;
    }
    seq.current++;
    setGs((prev) => (JSON.stringify(prev) === JSON.stringify(s) ? prev : s));
  };

  const post = async (path: string, body?: unknown) => {
    const s = await apiCall("POST", path, body, ctrl.current?.signal);
    apply(s);
    return s;
  };

  useEffect(() => {
    const ac = new AbortController();
    ctrl.current = ac;
    let alive = true;
    (async () => {
      try {
        const s = await apiCall("POST", joinPath, joinBody, ac.signal);
        if (alive) apply(s);
      } catch (e: any) {
        if (alive && !ac.signal.aborted) setErr(e?.message || String(e));
      }
    })();
    const timer = setInterval(async () => {
      if (!alive || ac.signal.aborted) return;
      const at = seq.current;
      try {
        const s = await apiCall("GET", statePath + "?instance=" + encodeURIComponent(instance) + "&id=" + myId, undefined, ac.signal);
        if (!alive || seq.current !== at) return;
        apply(s);
      } catch (e: any) {
        if (e?.status === 404 && alive) {
          seq.current++;
          srvSeq.current = -1;
          setGs((prev) => (JSON.stringify(prev) === JSON.stringify(initial) ? prev : initial));
        }
      }
    }, 1000);
    return () => {
      alive = false;
      clearInterval(timer);
      ac.abort();
    };
  }, []);

  return { gs, setGs, err, post };
}
