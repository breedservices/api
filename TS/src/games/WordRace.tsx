import { useEffect, useRef, useState } from "react";
import { useActivityGame } from "./useGame";
import { ensureAudio, sndBad, sndClick, sndGood, sndJoin, sndLose, sndWin } from "../sound";
import { BackButton, DrawIcon, ResetIcon, SadIcon, TrophyIcon } from "./icons";

type Progress = { id: string; name: string; avatar: string; tries: number; solved: boolean };
type Row = { word: string; marks: string[] };
type WrState = {
  players: Progress[];
  you: boolean;
  rows: Row[];
  tries: number;
  max: number;
  solved: boolean;
  winner: string;
  secret: string;
  round: number;
  started: boolean;
};

const markCls: Record<string, string> = {
  green: "border-[#1a7f4b] bg-[#1a7f4b] text-white",
  yellow: "border-[#b58b1a] bg-[#b58b1a] text-white",
  gray: "border-[#3a2a34] bg-[#3a2a34] text-[#c9b3c0]",
};

export default function WordRace(props: {
  user: { id: string; username: string; avatar?: string };
  instance: string;
  onHome: () => void;
  onParty: (n: number, details?: string, state?: string, max?: number) => void;
}) {
  const { user, instance, onHome, onParty } = props;
  const [notice, setNotice] = useState("");
  const [word, setWord] = useState("");
  const prevPlayers = useRef(0);
  const lastWinner = useRef("");
  const shownSize = useRef(0);
  const { gs, err, post } = useActivityGame<WrState>(
    instance,
    user.id,
    "/activity/wordrace/join",
    "/activity/wordrace/state",
    { instance, id: user.id, name: user.username, avatar: user.avatar || "" },
    { players: [], you: false, rows: [], tries: 0, max: 6, solved: false, winner: "", secret: "", round: 1, started: false },
  );

  useEffect(() => () => onParty(0, "Playing breed games", "In activity"), [onParty]);

  useEffect(() => {
    if (!gs) return;
    if (gs.players.length > prevPlayers.current) sndJoin();
    prevPlayers.current = gs.players.length;
    if (gs.winner && gs.winner !== lastWinner.current) {
      lastWinner.current = gs.winner;
      if (gs.winner === user.id) sndWin();
      else if (gs.winner !== "none") sndLose();
    }
    if (!gs.winner) lastWinner.current = "";
    if (gs.players.length !== shownSize.current) {
      shownSize.current = gs.players.length;
      onParty(gs.players.length, "Playing Word Race", "/games", 10);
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

  const active = gs.started && gs.you && !gs.winner && !gs.solved && gs.tries < gs.max;
  let status: string;
  if (gs.winner === "none") status = `nobody solved it · word was ${gs.secret}`;
  else if (gs.winner) status = gs.winner === user.id ? "you win!" : "someone beat you to it";
  else if (!gs.started) status = "waiting for opponent…";
  else if (!gs.you) status = "spectating";
  else if (gs.solved) status = "solved!";
  else status = `${gs.max - gs.tries} tries left`;

  return (
    <>
      <BackButton onClick={onHome} />
      <div className="rise rounded-[20px] border border-[#452035] bg-[#190814]/60 px-4 pb-5 pt-4">
        <h2 className="mb-1 text-center text-xl font-bold text-[#fff0f6]">Word Race</h2>
        <div className="mb-3 text-center text-sm text-[#d69bb8]">round {gs.round} · guess the 5 letter word first</div>

        <div className="mb-3 flex flex-wrap justify-center gap-2">
          {gs.players.map((p) => (
            <span
              key={p.id}
              className={
                "flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs " +
                (p.solved ? "pcardactive border-[#1a7f4b] text-[#3ddc84]" : "border-[#452035] text-[#d69bb8]")
              }
            >
              {p.avatar ? <img className="h-5 w-5 rounded-full object-cover" src={p.avatar} alt="" /> : null}
              {p.name} · {p.solved ? "solved" : `${p.tries}/${gs.max}`}
            </span>
          ))}
        </div>

        <div className="mb-3 flex min-h-6 flex-col items-center gap-1">
          {gs.winner && (gs.winner === user.id ? <TrophyIcon /> : gs.winner === "none" ? <DrawIcon /> : <SadIcon />)}
          <div className="text-center text-[1.05rem] font-semibold text-[#fff0f6]">{status}</div>
        </div>

        <div className="mx-auto grid w-fit gap-1.5">
          {gs.rows.map((row, i) => {
            const dull = row.marks.every((m) => m === "gray");
            return (
              <div key={i} className={"grid grid-cols-5 gap-1.5 " + (dull ? "shake" : "")}>
                {row.word.split("").map((c, j) => (
                  <span
                    key={j}
                    style={{ animationDelay: `${j * 70}ms` }}
                    className={"letterpop flex h-11 w-11 items-center justify-center rounded-lg border text-lg font-extrabold " + (markCls[row.marks[j]] || "")}
                  >
                    {c}
                  </span>
                ))}
              </div>
            );
          })}
          {Array.from({ length: Math.max(0, gs.max - gs.rows.length) }).map((_, i) => (
            <div key={"e" + i} className="grid grid-cols-5 gap-1.5 opacity-30">
              {Array.from({ length: 5 }).map((__, j) => (
                <span key={j} className="h-11 w-11 rounded-lg border border-[#452035]" />
              ))}
            </div>
          ))}
        </div>

        {active && (
          <form
            className="mx-auto mt-4 flex w-[min(300px,92%)] gap-2"
            onSubmit={async (e) => {
              e.preventDefault();
              ensureAudio();
              sndClick();
              const w = word.trim().toLowerCase();
              if (w.length !== 5) {
                setNotice("enter 5 letters");
                return;
              }
              try {
                const s: WrState = await post("/activity/wordrace/guess", { instance, id: user.id, word: w });
                if (s.solved) sndGood();
                else if (s.rows.length && s.rows[s.rows.length - 1].word.toLowerCase() === w) {
                  const marks = s.rows[s.rows.length - 1].marks;
                  if (marks.every((m) => m === "gray")) sndBad();
                }
                setWord("");
                setNotice("");
              } catch (er: any) {
                setNotice(er?.message || String(er));
              }
            }}
          >
            <input
              className="min-w-0 flex-1 rounded-xl border border-[#452035] bg-[#2b1220] px-3 py-2 text-center text-lg font-bold uppercase tracking-[.35em] text-[#f3e3ec] outline-none focus:border-[#ff5c8a]"
              maxLength={5}
              value={word}
              placeholder="word"
              onChange={(e) => setWord(e.target.value.replace(/[^a-zA-Z]/g, ""))}
            />
            <button className="rounded-xl bg-gradient-to-br from-[#ff5c8a] to-[#f23d6e] px-4 font-bold text-white" type="submit">
              go
            </button>
          </form>
        )}
        {notice && (
          <div key={notice} className="shake mt-2 text-center text-sm text-[#f23f43]">
            {notice}
          </div>
        )}

        {(gs.winner === user.id || gs.winner === "none") && (
          <button
            className="mx-auto mt-4 flex items-center gap-2 rounded-full bg-gradient-to-br from-[#ff5c8a] to-[#f23d6e] px-6 py-2.5 font-bold text-white transition hover:brightness-110"
            onClick={async () => {
              ensureAudio();
              try {
                await post("/activity/wordrace/reset", { instance, id: user.id });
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
