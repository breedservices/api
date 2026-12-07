import { useEffect, useRef } from "react";
import { useActivityGame } from "./useGame";
import { ensureAudio, sndBad, sndClick, sndDraw, sndGood, sndJoin, sndLose, sndWin } from "../sound";
import { BackButton, DrawIcon, ResetIcon, SadIcon, TrophyIcon } from "./icons";

type Player = { id: string; name: string; avatar: string };
type MemState = {
  cards: string[];
  matched: boolean[];
  flipped: number[];
  players: Player[];
  turn: string;
  you: boolean;
  scores: Record<string, number>;
  winner: string;
  started: boolean;
  lock_ms: number;
};

export default function MemoryMatch(props: {
  user: { id: string; username: string; avatar?: string };
  instance: string;
  onHome: () => void;
  onParty: (n: number, details?: string, state?: string, max?: number) => void;
}) {
  const { user, instance, onHome, onParty } = props;
  const prevMatched = useRef(0);
  const prevFlipped = useRef(0);
  const prevPlayers = useRef(0);
  const lastWinner = useRef("");
  const shownSize = useRef(0);
  const { gs, err, post } = useActivityGame<MemState>(
    instance,
    user.id,
    "/activity/memory/join",
    "/activity/memory/state",
    { instance, id: user.id, name: user.username, avatar: user.avatar || "" },
    { cards: [], matched: [], flipped: [], players: [], turn: "", you: false, scores: {}, winner: "", started: false, lock_ms: 0 },
  );

  useEffect(() => () => onParty(0, "Playing breed games", "In activity"), [onParty]);

  useEffect(() => {
    if (!gs) return;
    if (gs.players.length > prevPlayers.current) sndJoin();
    prevPlayers.current = gs.players.length;

    const matchedNow = gs.matched.filter(Boolean).length;
    if (matchedNow > prevMatched.current && gs.flipped.length === 0) sndGood();
    if (prevFlipped.current === 2 && gs.flipped.length === 0 && matchedNow === prevMatched.current) sndBad();
    prevMatched.current = matchedNow;
    prevFlipped.current = gs.flipped.length;

    if (gs.winner && gs.winner !== lastWinner.current) {
      lastWinner.current = gs.winner;
      if (gs.winner === "draw") sndDraw();
      else if (gs.winner === user.id) sndWin();
      else sndLose();
    }
    if (!gs.winner) lastWinner.current = "";

    if (gs.players.length !== shownSize.current) {
      shownSize.current = gs.players.length;
      onParty(gs.players.length, "Playing Memory Match", "/games", 4);
    }
  }, [gs, user.id, onParty]);

  if (err)
    return (
      <>
        <BackButton onClick={onHome} />
        <div className="py-8 text-center">game error: {err}</div>
      </>
    );
  if (!gs) return null;

  const mine = gs.started && gs.you && gs.turn === user.id && !gs.winner && gs.lock_ms === 0;
  let status: string;
  if (gs.winner === "draw") status = "draw!";
  else if (gs.winner) status = gs.winner === user.id ? "you win!" : "you lose";
  else if (!gs.started) status = "waiting for opponent…";
  else if (!gs.you) status = "spectating";
  else if (gs.lock_ms > 0) status = "no match…";
  else status = gs.turn === user.id ? "your turn" : "waiting for opponent…";
  const statusCls =
    gs.winner === user.id ? "text-[#3ddc84]" : gs.winner && gs.winner !== "draw" ? "text-[#f23f43]" : "text-[#fff0f6]";

  const players = gs.players.map((p) => (
    <div
      key={p.id}
      className={
        "rounded-2xl border px-2 py-2 text-center transition " +
        (gs.turn === p.id && !gs.winner
          ? "pcardactive border-[#ff5c8a] bg-[#2b1220]"
          : "border-[#452035] bg-[#2b1220]")
      }
    >
      {p.avatar ? (
        <img className="mx-auto mb-1 block h-9 w-9 rounded-full object-cover" src={p.avatar} alt="" />
      ) : (
        <div className="mx-auto mb-1 flex h-9 w-9 items-center justify-center rounded-full bg-[#452035] font-extrabold">
          {(p.name[0] || "?").toUpperCase()}
        </div>
      )}
      <div className="truncate text-xs text-[#d69bb8]">{p.name}</div>
      <div className="text-lg font-extrabold text-[#ff7aa2]">{gs.scores[p.id] || 0}</div>
    </div>
  ));

  return (
    <>
      <BackButton onClick={onHome} />
      <div className="rise rounded-[20px] border border-[#452035] bg-[#190814]/60 px-4 pb-5 pt-4">
        <h2 className="mb-3 text-center text-xl font-bold text-[#fff0f6]">Memory Match</h2>
        <div className="mb-3 grid grid-cols-2 gap-2 sm:grid-cols-4">{players}</div>

        <div className="mb-4 flex min-h-6 flex-col items-center gap-1.5">
          {gs.winner === "draw" ? <DrawIcon /> : gs.winner === user.id ? <TrophyIcon /> : gs.winner ? <SadIcon /> : null}
          <div className={"text-center text-[1.05rem] font-semibold " + statusCls}>{status}</div>
        </div>

        <div className="mx-auto grid w-[min(340px,92vw)] grid-cols-4 gap-2">
          {gs.cards.map((c, i) => {
            const isMatched = gs.matched[i];
            const isShown = c !== "";
            return (
              <button
                key={i}
                className={
                  "flex aspect-square items-center justify-center rounded-xl border text-3xl transition " +
                  (isMatched
                    ? "border-[#1a7f4b] bg-[#123524]"
                    : isShown
                      ? "flipin border-[#ff5c8a] bg-[#2b1220]"
                      : "border-[#452035] bg-[#2b1220] hover:border-[#ff5c8a]")
                }
                disabled={!mine || isMatched || isShown}
                onClick={async () => {
                  ensureAudio();
                  sndClick();
                  try {
                    await post("/activity/memory/flip", { instance, id: user.id, cell: i });
                  } catch {}
                }}
              >
                {isShown ? c : "?"}
              </button>
            );
          })}
        </div>

        {(gs.winner === user.id || gs.winner === "draw") && (
          <button
            className="mx-auto mt-4 flex items-center gap-2 rounded-full bg-gradient-to-br from-[#ff5c8a] to-[#f23d6e] px-6 py-2.5 font-bold text-white transition hover:brightness-110"
            onClick={async () => {
              ensureAudio();
              try {
                await post("/activity/memory/reset", { instance, id: user.id });
              } catch {}
            }}
          >
            <ResetIcon />
            next round
          </button>
        )}
      </div>
    </>
  );
}
