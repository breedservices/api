import { useEffect, useRef, useState } from "react";
import { useActivityGame } from "./useGame";

type Player = { id: string; name: string; symbol: string; avatar: string };
type GameState = {
  board: string[];
  turn: string;
  winner: string;
  line: number[] | null;
  players: Player[];
  you: string;
  started: boolean;
};

import { beep, ensureAudio, sndDraw, sndLose, sndPlace, sndWin } from "../sound";
import { BackButton, DrawIcon, OMark, ResetIcon, SadIcon, TrophyIcon, XMark } from "./icons";

export default function TicTacToe(props: {
  user: { id: string; username: string };
  instance: string;
  onHome: () => void;
  onParty: (n: number, details?: string, state?: string) => void;
}) {
  const { user, instance, onHome, onParty } = props;
  const [scores, setScores] = useState<Record<string, number>>({});
  const lastBoard = useRef<string[] | null>(null);
  const lastWinner = useRef("");
  const shownSize = useRef(0);
  const { gs, err, post } = useActivityGame<GameState>(
    instance,
    user.id,
    "/activity/join",
    "/activity/state",
    { instance, id: user.id, name: user.username, avatar: (user as any).avatar || "" },
    { board: ["", "", "", "", "", "", "", "", ""], turn: "", winner: "", line: null, players: [], you: "", started: false },
  );

  useEffect(() => () => onParty(0, "Playing breed games", "In activity"), [onParty]);

  useEffect(() => {
    if (!gs) return;
    if (lastBoard.current) {
      for (let i = 0; i < 9; i++) {
        if (gs.board[i] && !lastBoard.current[i]) sndPlace(gs.board[i]);
      }
    }
    lastBoard.current = gs.board.slice();

    if (gs.winner && gs.winner !== lastWinner.current) {
      lastWinner.current = gs.winner;
      if (gs.winner === "draw") {
        sndDraw();
      } else {
        setScores((sc) => ({ ...sc, [gs.winner]: (sc[gs.winner] || 0) + 1 }));
        if (gs.winner === user.id) sndWin();
        else sndLose();
      }
    }
    if (!gs.winner) lastWinner.current = "";

    const n = gs.players.length;
    if (n !== shownSize.current) {
      shownSize.current = n;
      onParty(n, "Playing Tic-Tac-Toe", "/games");
    }
  }, [gs, user.id, onParty]);

  if (err)
    return (
      <>
        <BackButton onClick={onHome} />
        <div className="py-8 text-center text-[#f3e3ec]">game error: {err}</div>
      </>
    );
  if (!gs) return null;

  const mine = gs.started && gs.you && gs.turn === user.id;
  let status: string;
  if (gs.winner === "draw") status = "draw!";
  else if (gs.winner) status = gs.winner === user.id ? "you win!" : "you lose";
  else if (!gs.started) status = "waiting for opponent…";
  else if (gs.you === "") status = "spectating";
  else status = mine ? "your turn (" + gs.you + ")" : "waiting for opponent…";
  const statusCls =
    gs.winner === user.id
      ? "text-[#3ddc84]"
      : gs.winner && gs.winner !== "draw"
        ? "text-[#f23f43]"
        : "text-[#fff0f6]";

  const cards = gs.players.map((p) => {
    const active = gs.turn === p.id && !gs.winner;
    return (
      <div
        key={p.id}
        className={
          "rounded-2xl border px-2 py-3 text-center transition " +
          (active
            ? "pcardactive border-[#ff5c8a] bg-[#2b1220] shadow-[0_0_18px_rgba(255,92,138,.35)]"
            : "border-[#452035] bg-[#2b1220]")
        }
      >
        {p.avatar ? (
          <img className="mx-auto mb-1.5 block h-11 w-11 rounded-full object-cover" src={p.avatar} alt="" />
        ) : (
          <div className="mx-auto mb-1.5 flex h-11 w-11 items-center justify-center rounded-full bg-[#452035] font-extrabold text-[#fff0f6]">
            {(p.name[0] || "?").toUpperCase()}
          </div>
        )}
        <div className="truncate text-sm text-[#d69bb8]">{p.name}</div>
        <div className={"text-2xl font-extrabold leading-tight " + (p.symbol === "X" ? "text-[#ff7aa2]" : "text-[#c4b5fd]")}>
          {p.symbol}
        </div>
        <div className="text-xs font-bold text-[#b5bac1]">{scores[p.id] || 0}</div>
      </div>
    );
  });
  const waiting =
    gs.players.length < 2 ? (
      <div className="rounded-2xl border border-[#452035] bg-[#2b1220] px-2 py-3 text-center opacity-60">
        <div className="mx-auto mb-1.5 flex h-11 w-11 items-center justify-center rounded-full bg-[#452035] font-extrabold text-[#fff0f6]">
          ?
        </div>
        <div className="truncate text-sm text-[#d69bb8]">waiting…</div>
        <div className="text-2xl font-extrabold leading-tight">?</div>
        <div className="text-xs font-bold text-[#b5bac1]">0</div>
      </div>
    ) : null;

  return (
    <>
      <BackButton onClick={onHome} />
      <div className="rise rounded-[20px] border border-[#452035] bg-[#190814]/60 px-4 pb-5 pt-4">
        <h2 className="mb-3 text-center text-xl font-bold text-[#fff0f6]">Tic-Tac-Toe</h2>
        <div className="mb-3 grid grid-cols-2 gap-2">
          {cards}
          {waiting}
        </div>
        <div className="mb-4 mt-1 flex min-h-6 flex-col items-center gap-1.5">
          {gs.winner === "draw" ? <DrawIcon /> : gs.winner === user.id ? <TrophyIcon /> : gs.winner ? <SadIcon /> : null}
          <div className={"text-center text-[1.05rem] font-semibold " + statusCls}>{status}</div>
        </div>
        <div className="mx-auto grid w-[min(340px,92vw)] grid-cols-3 gap-2">
          {gs.board.map((c, i) => {
            const win = gs.line && gs.line.includes(i);
            return (
              <button
                key={i}
                className={
                  "cell flex items-center justify-center" +
                  (c === "X" ? " x" : c === "O" ? " o" : "") +
                  (win ? " win" : "") +
                  (c ? " cellfilled" : "")
                }
                disabled={!mine || !!c || !!gs.winner}
                onClick={async () => {
                  ensureAudio();
                  try {
                    await post("/activity/move", { instance, id: user.id, cell: i });
                  } catch {}
                }}
              >
                {c === "X" ? <XMark /> : c === "O" ? <OMark /> : null}
              </button>
            );
          })}
        </div>
        {(gs.winner === user.id || gs.winner === "draw") && (
          <button
            className="mx-auto mt-5 flex items-center gap-2 rounded-full bg-gradient-to-br from-[#ff5c8a] to-[#f23d6e] px-6 py-2.5 font-bold text-white transition hover:brightness-110"
            onClick={async () => {
              ensureAudio();
              beep(660, 0.08, "triangle", 0.08);
              try {
                await post("/activity/reset", { instance, id: user.id });
              } catch {}
            }}
          >
            <ResetIcon />
            reset
          </button>
        )}
      </div>
    </>
  );
}
