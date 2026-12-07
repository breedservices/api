import { useEffect, useRef } from "react";
import { useActivityGame } from "./useGame";
import { beep, ensureAudio, sndClick, sndDraw, sndJoin, sndLose, sndWin } from "../sound";
import { BackButton, DrawIcon, PaperIcon, ResetIcon, RockIcon, SadIcon, ScissorsIcon, TrophyIcon } from "./icons";

type Player = { id: string; name: string; avatar: string };
type RpsState = {
  players: Player[];
  you: boolean;
  your_pick: string;
  opp_chosen: boolean;
  picks: Record<string, string>;
  scores: Record<string, number>;
  round: number;
  winner: string;
  started: boolean;
};

const choices = ["rock", "paper", "scissors"];

function ChoiceIcon({ c }: { c: string }) {
  if (c === "rock") return <RockIcon />;
  if (c === "paper") return <PaperIcon />;
  return <ScissorsIcon />;
}

export default function RockPaperScissors(props: {
  user: { id: string; username: string; avatar?: string };
  instance: string;
  onHome: () => void;
  onParty: (n: number, details?: string, state?: string) => void;
}) {
  const { user, instance, onHome, onParty } = props;
  const lastWinner = useRef("");
  const shownSize = useRef(0);
  const prevPlayers = useRef(0);
  const { gs, err, post } = useActivityGame<RpsState>(
    instance,
    user.id,
    "/activity/rps/join",
    "/activity/rps/state",
    { instance, id: user.id, name: user.username, avatar: user.avatar || "" },
    { players: [], you: false, your_pick: "", opp_chosen: false, picks: {}, scores: {}, round: 1, winner: "", started: false },
  );

  useEffect(() => () => onParty(0, "Playing breed games", "In activity"), [onParty]);

  useEffect(() => {
    if (!gs) return;
    if (gs.players.length > prevPlayers.current) sndJoin();
    prevPlayers.current = gs.players.length;
    if (gs.winner && gs.winner !== lastWinner.current) {
      lastWinner.current = gs.winner;
      if (gs.winner === "draw") sndDraw();
      else if (gs.winner === user.id) sndWin();
      else sndLose();
    }
    if (!gs.winner) lastWinner.current = "";
    if (gs.players.length !== shownSize.current) {
      shownSize.current = gs.players.length;
      onParty(gs.players.length, "Playing Rock-Paper-Scissors", "/games");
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

  const opp = gs.players.find((p) => p.id !== user.id);
  const me = gs.players.find((p) => p.id === user.id);
  const scoreLine = gs.players.map((p) => `${p.name}: ${gs.scores[p.id] || 0}`).join("  ·  ");
  let status: string;
  if (!gs.started) status = "waiting for opponent…";
  else if (gs.winner === "draw") status = "draw!";
  else if (gs.winner) status = gs.winner === user.id ? "you win the round!" : "you lose the round";
  else if (!gs.you) status = "spectating";
  else if (gs.your_pick) status = "waiting for opponent to pick…";
  else status = "pick your move";

  return (
    <>
      <BackButton onClick={onHome} />
      <div className="rise rounded-[20px] border border-[#452035] bg-[#190814]/60 px-4 pb-5 pt-4">
        <h2 className="mb-1 text-center text-xl font-bold text-[#fff0f6]">Rock-Paper-Scissors</h2>
        <div className="mb-3 text-center text-sm text-[#d69bb8]">round {gs.round} · {scoreLine || "no score yet"}</div>

        <div className="mb-4 grid grid-cols-2 gap-2">
          {[me, opp].map((p, i) =>
            p ? (
              <div key={p.id} className="rounded-2xl border border-[#452035] bg-[#2b1220] px-2 py-3 text-center">
                {p.avatar ? (
                  <img className="mx-auto mb-1.5 block h-11 w-11 rounded-full object-cover" src={p.avatar} alt="" />
                ) : (
                  <div className="mx-auto mb-1.5 flex h-11 w-11 items-center justify-center rounded-full bg-[#452035] font-extrabold">
                    {(p.name[0] || "?").toUpperCase()}
                  </div>
                )}
                <div className="truncate text-sm text-[#d69bb8]">{p.name}</div>
                <div className="mt-1 flex h-10 items-center justify-center text-[#ff7aa2]">
                  {gs.winner && gs.picks[p.id] ? (
                    <span className="flipin" key={gs.round + gs.picks[p.id]}>
                      <ChoiceIcon c={gs.picks[p.id]} />
                    </span>
                  ) : p.id !== user.id && gs.opp_chosen ? (
                    <span className="text-xs">picked</span>
                  ) : (
                    <span className="text-xs text-[#9a5f80]">…</span>
                  )}
                </div>
              </div>
            ) : (
              <div key={i} className="rounded-2xl border border-[#452035] bg-[#2b1220] px-2 py-3 text-center opacity-60">
                <div className="mx-auto mb-1.5 flex h-11 w-11 items-center justify-center rounded-full bg-[#452035] font-extrabold">?</div>
                <div className="text-sm text-[#d69bb8]">waiting…</div>
                <div className="mt-1 h-10" />
              </div>
            ),
          )}
        </div>

        <div className="mb-4 flex min-h-6 flex-col items-center gap-1.5">
          {gs.winner === "draw" ? <DrawIcon /> : gs.winner === user.id ? <TrophyIcon /> : gs.winner ? <SadIcon /> : null}
          <div className="text-center text-[1.05rem] font-semibold text-[#fff0f6]">{status}</div>
        </div>

        {gs.you && gs.started && !gs.winner && !gs.your_pick && (
          <div className="grid grid-cols-3 gap-2">
            {choices.map((c) => (
              <button
                key={c}
                className="flex flex-col items-center gap-1 rounded-2xl border border-[#452035] bg-[#2b1220] py-3 text-[#ff7aa2] transition hover:-translate-y-px hover:border-[#ff5c8a]"
                onClick={async () => {
                  ensureAudio();
                  sndClick();
                  beep(600, 0.08, "triangle", 0.1);
                  try {
                    await post("/activity/rps/pick", { instance, id: user.id, choice: c });
                  } catch {}
                }}
              >
                <ChoiceIcon c={c} />
                <span className="text-xs font-bold text-[#f3e3ec]">{c}</span>
              </button>
            ))}
          </div>
        )}

        {(gs.winner === user.id || gs.winner === "draw") && (
          <button
            className="mx-auto mt-3 flex items-center gap-2 rounded-full bg-gradient-to-br from-[#ff5c8a] to-[#f23d6e] px-6 py-2.5 font-bold text-white transition hover:brightness-110"
            onClick={async () => {
              ensureAudio();
              beep(660, 0.08, "triangle", 0.08);
              try {
                await post("/activity/rps/reset", { instance, id: user.id });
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
