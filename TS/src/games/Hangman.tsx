import { useEffect, useRef, useState } from "react";
import { useActivityGame } from "./useGame";
import { beep, ensureAudio, sndBad, sndGood, sndJoin, sndLetter, sndLose, sndWin } from "../sound";
import { BackButton, ResetIcon } from "./icons";

type Player = { id: string; name: string; avatar: string };
type HangState = {
  players: Player[];
  you: "setter" | "guesser" | "spectator";
  phase: string;
  setter: string;
  pattern: string[];
  word: string;
  guessed: string[];
  misses: number;
  max_misses: number;
  winner: string;
  scores: Record<string, number>;
  started: boolean;
};

const alphabet = "abcdefghijklmnopqrstuvwxyz".split("");

function Gallows({ misses }: { misses: number }) {
  return (
    <svg viewBox="0 0 120 120" className="mx-auto h-28 w-28" fill="none" stroke="#d69bb8" strokeWidth="4" strokeLinecap="round" aria-hidden>
      <path d="M20 108h80M40 108V12h44M84 12v16" />
      {misses > 0 && <circle cx="84" cy="40" r="12" stroke="#ff7aa2" />}
      {misses > 1 && <path d="M84 52v26" stroke="#ff7aa2" />}
      {misses > 2 && <path d="M84 60l-14 12" stroke="#ff7aa2" />}
      {misses > 3 && <path d="M84 60l14 12" stroke="#ff7aa2" />}
      {misses > 4 && <path d="M84 78l-12 18" stroke="#ff7aa2" />}
      {misses > 5 && <path d="M84 78l12 18" stroke="#ff7aa2" />}
    </svg>
  );
}

export default function Hangman(props: {
  user: { id: string; username: string; avatar?: string };
  instance: string;
  onHome: () => void;
  onParty: (n: number, details?: string, state?: string, max?: number) => void;
}) {
  const { user, instance, onHome, onParty } = props;
  const [notice, setNotice] = useState("");
  const [word, setWord] = useState("");
  const lastWinner = useRef("");
  const lastMisses = useRef(0);
  const shownSize = useRef(0);
  const prevPlayers = useRef(0);
  const { gs, err, post } = useActivityGame<HangState>(
    instance,
    user.id,
    "/activity/hangman/join",
    "/activity/hangman/state",
    { instance, id: user.id, name: user.username, avatar: user.avatar || "" },
    { players: [], you: "spectator", phase: "", setter: "", pattern: [], word: "", guessed: [], misses: 0, max_misses: 6, winner: "", scores: {}, started: false },
  );

  useEffect(() => () => onParty(0, "Playing breed games", "In activity"), [onParty]);

  useEffect(() => {
    if (!gs) return;
    if (gs.players.length > prevPlayers.current) sndJoin();
    prevPlayers.current = gs.players.length;
    if (gs.misses > lastMisses.current) sndBad();
    lastMisses.current = gs.misses;
    if (gs.winner && gs.winner !== lastWinner.current) {
      lastWinner.current = gs.winner;
      if (gs.winner === user.id) sndWin();
      else sndLose();
    }
    if (!gs.winner) lastWinner.current = "";
    if (gs.players.length !== shownSize.current) {
      shownSize.current = gs.players.length;
      onParty(gs.players.length, "Playing Hangman", "/games", 10);
    }
  }, [gs, user.id, onParty]);

  if (err) {
    return (
      <>
        <BackButton onClick={onHome} />
        <div className="py-8 text-center text-[#f3e3ec]">game error: {err}</div>
      </>
    );
  }
  if (!gs) return <BackButton onClick={onHome} />;

  const setter = gs.players.find((p) => p.id === gs.setter);
  const scoreLine = gs.players.map((p) => `${p.name}: ${gs.scores[p.id] || 0}`).join("  ·  ");
  let status: string;
  if (!gs.started) status = "waiting for opponent…";
  else if (gs.winner) status = gs.winner === user.id ? "you win!" : "you lose";
  else if (gs.you === "spectator") status = "spectating";
  else if (gs.phase === "picking") status = gs.you === "setter" ? "pick a word" : `${setter?.name || "opponent"} is picking a word…`;
  else status = gs.you === "setter" ? "your word is being guessed" : `guess · ${gs.max_misses - gs.misses} misses left`;

  return (
    <>
      <BackButton onClick={onHome} />
      <div className="rise rounded-[20px] border border-[#452035] bg-[#190814]/60 px-4 pb-5 pt-4">
        <h2 className="mb-1 text-center text-xl font-bold text-[#fff0f6]">Hangman</h2>
        <div className="mb-2 text-center text-sm text-[#d69bb8]">{scoreLine || "no score yet"}</div>
        <div key={gs.misses} className={gs.misses ? "shake" : ""}>
          <Gallows misses={gs.misses} />
        </div>
        <div className="mb-3 flex flex-wrap justify-center gap-1.5">
          {gs.pattern.map((c, i) => (
            <span
              key={i + c}
              className={
                "flex h-9 min-w-7 items-center justify-center rounded-md px-1 text-xl font-extrabold " +
                (c === "_" ? "border-b-2 border-[#6b3350] text-transparent" : "letterpop bg-[#2b1220] text-[#fff0f6]")
              }
            >
              {c === "_" ? "?" : c === " " ? "\u00a0" : c}
            </span>
          ))}
        </div>
        <div className="mb-3 text-center text-[1.05rem] font-semibold text-[#fff0f6]">{status}</div>

        {gs.you === "setter" && gs.phase === "picking" && gs.started && (
          <form
            className="flex gap-2"
            onSubmit={async (e) => {
              e.preventDefault();
              ensureAudio();
              try {
                await post("/activity/hangman/word", { instance, id: user.id, word });
                setWord("");
                setNotice("");
              } catch (er: any) {
                setNotice(er?.message || String(er));
              }
            }}
          >
            <input
              className="min-w-0 flex-1 rounded-xl border border-[#452035] bg-[#2b1220] px-3 py-2 text-[#f3e3ec] outline-none focus:border-[#ff5c8a]"
              placeholder="secret word…"
              value={word}
              maxLength={45}
              onChange={(e) => setWord(e.target.value)}
            />
            <button className="rounded-xl bg-gradient-to-br from-[#ff5c8a] to-[#f23d6e] px-4 font-bold text-white" type="submit">
              set
            </button>
          </form>
        )}
        {notice && <div className="mt-2 text-center text-sm text-[#f23f43]">{notice}</div>}

        {gs.you === "guesser" && gs.phase === "playing" && !gs.winner && (
          <div className="grid grid-cols-7 gap-1.5">
            {alphabet.map((l) => {
              const used = gs.guessed.includes(l);
              return (
                <button
                  key={l}
                  disabled={used}
                  className={
                    "rounded-lg py-1.5 text-sm font-bold uppercase transition " +
                    (used ? "bg-[#2b1220] text-[#6b4a5c]" : "bg-[#2b1220] text-[#f3e3ec] hover:bg-[#452035]")
                  }
                  onClick={async () => {
                    ensureAudio();
                    sndLetter();
                    try {
                      const misses = gs.misses;
                      const s: HangState = await post("/activity/hangman/guess", { instance, id: user.id, letter: l });
                      if (s.misses === misses) sndGood();
                    } catch {}
                  }}
                >
                  {l}
                </button>
              );
            })}
          </div>
        )}

        {gs.winner && (
          <div className="mt-3 text-center text-sm text-[#d69bb8]">
            the word was <span className="font-bold text-[#fff0f6]">{gs.word}</span>
          </div>
        )}

        {gs.winner === user.id && (
          <button
            className="mx-auto mt-3 flex items-center gap-2 rounded-full bg-gradient-to-br from-[#ff5c8a] to-[#f23d6e] px-6 py-2.5 font-bold text-white transition hover:brightness-110"
            onClick={async () => {
              ensureAudio();
              beep(660, 0.08, "triangle", 0.08);
              try {
                await post("/activity/hangman/reset", { instance, id: user.id });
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
