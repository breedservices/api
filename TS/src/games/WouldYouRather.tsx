import { useEffect, useRef } from "react";
import { useActivityGame } from "./useGame";
import { ensureAudio, sndClick, sndJoin } from "../sound";
import { BackButton } from "./icons";

type Player = { id: string; name: string; avatar: string };
type WyrState = {
  players: Player[];
  you: boolean;
  a: string;
  b: string;
  round: number;
  voted: boolean;
  vote: number;
  votes: Record<string, number>;
  counts: number[];
  revealed: boolean;
  waiting: number;
};

export default function WouldYouRather(props: {
  user: { id: string; username: string; avatar?: string };
  instance: string;
  onHome: () => void;
  onParty: (n: number, details?: string, state?: string, max?: number) => void;
}) {
  const { user, instance, onHome, onParty } = props;
  const prevPlayers = useRef(0);
  const shownSize = useRef(0);
  const { gs, err, post } = useActivityGame<WyrState>(
    instance,
    user.id,
    "/activity/wyr/join",
    "/activity/wyr/state",
    { instance, id: user.id, name: user.username, avatar: user.avatar || "" },
    { players: [], you: false, a: "", b: "", round: 1, voted: false, vote: 0, votes: {}, counts: [0, 0], revealed: false, waiting: 0 },
  );

  useEffect(() => () => onParty(0, "Playing breed games", "In activity"), [onParty]);

  useEffect(() => {
    if (!gs) return;
    if (gs.players.length > prevPlayers.current) sndJoin();
    prevPlayers.current = gs.players.length;
    if (gs.players.length !== shownSize.current) {
      shownSize.current = gs.players.length;
      onParty(gs.players.length, "Playing Would You Rather", "/games", 10);
    }
  }, [gs, onParty]);

  if (err) {
    return (
      <>
        <BackButton onClick={onHome} />
        <div className="py-8 text-center text-[#f3e3ec]">game error: {err}</div>
      </>
    );
  }
  if (!gs) return <BackButton onClick={onHome} />;

  const total = gs.counts[0] + gs.counts[1];
  const pct = (n: number) => (total === 0 ? 0 : Math.round((n * 100) / total));

  const voters = (choice: number) =>
    gs.players.filter((p) => gs.revealed && gs.votes[p.id] === choice);

  const option = (choice: number, text: string) => {
    const active = gs.voted && gs.vote === choice;
    const count = gs.counts[choice];
    const mine = voters(choice);
    const accent = choice === 0 ? "ff5c8a" : "c4b5fd";
    return (
      <button
        className={
          "rise relative w-full overflow-hidden rounded-2xl border px-4 py-4 text-left transition " +
          (active
            ? "border-[#ff5c8a] bg-[#2b1220] shadow-[0_0_20px_rgba(255,92,138,.2)]"
            : "border-[#452035] bg-[#2b1220]/70") +
          (gs.voted ? " cursor-default" : " hover:-translate-y-px hover:border-[#ff5c8a]")
        }
        disabled={gs.voted || !gs.you}
        onClick={async () => {
          ensureAudio();
          sndClick();
          try {
            await post("/activity/wyr/vote", { instance, id: user.id, choice });
          } catch {}
        }}
      >
        {gs.revealed && (
          <span
            className="absolute inset-y-0 left-0 transition-all duration-500"
            style={{ width: pct(count) + "%", background: `#${accent}26` }}
          />
        )}
        <span className="relative flex flex-col gap-2">
          <span className="flex items-start justify-between gap-3">
            <span className="flex items-start gap-2.5 text-[1.02rem] font-semibold text-[#f3e3ec]">
              <span
                className="mt-0.5 flex h-6 w-6 flex-none items-center justify-center rounded-full text-xs font-extrabold"
                style={{ background: `#${accent}2e`, color: `#${accent}` }}
              >
                {choice === 0 ? "A" : "B"}
              </span>
              <span>{text}</span>
            </span>
            <span className="flex-none text-sm font-bold text-[#ff7aa2]">
              {gs.revealed ? `${count} · ${pct(count)}%` : active ? "your pick" : ""}
            </span>
          </span>
          {mine.length > 0 && (
            <span className="flex flex-wrap gap-1 pl-8">
              {mine.map((p) =>
                p.avatar ? (
                  <img key={p.id} className="flipin h-6 w-6 rounded-full object-cover" src={p.avatar} alt={p.name} title={p.name} />
                ) : (
                  <span key={p.id} className="flipin flex h-6 w-6 items-center justify-center rounded-full bg-[#452035] text-[10px] font-bold" title={p.name}>
                    {(p.name[0] || "?").toUpperCase()}
                  </span>
                ),
              )}
            </span>
          )}
        </span>
      </button>
    );
  };

  return (
    <>
      <BackButton onClick={onHome} />
      <div className="rise overflow-hidden rounded-[20px] border border-[#452035] bg-[#190814]/60">
        <div className="border-b border-[#452035] bg-gradient-to-br from-[#33102a] to-[#190814] px-4 py-5 text-center">
          <div className="mx-auto mb-2 flex h-10 w-10 items-center justify-center rounded-full bg-[#ff5c8a]/15 text-xl font-extrabold text-[#ff7aa2]">
            ?
          </div>
          <h2 className="text-xl font-bold text-[#fff0f6]">Would You Rather</h2>
          <div className="mt-0.5 text-sm text-[#d69bb8]">
            round {gs.round} · {gs.players.length} playing
          </div>
        </div>

        <div className="px-4 pb-5 pt-4">
          <div className="mb-4 flex flex-wrap justify-center gap-1.5">
            {gs.players.map((p) => {
              const v = gs.votes[p.id];
              return (
                <span
                  key={p.id}
                  className={
                    "flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs " +
                    (gs.revealed
                      ? v === 0
                        ? "border-[#ff5c8a] text-[#ff7aa2]"
                        : "border-[#c4b5fd] text-[#c4b5fd]"
                      : "border-[#452035] text-[#d69bb8]")
                  }
                >
                  {p.avatar ? <img className="h-4 w-4 rounded-full object-cover" src={p.avatar} alt="" /> : null}
                  {p.name}
                  {gs.revealed ? (v === 0 ? " · A" : " · B") : ""}
                </span>
              );
            })}
          </div>

          <div className="grid gap-2">
            {option(0, gs.a)}
            <div className="text-center text-xs font-bold uppercase tracking-widest text-[#9a5f80]">or</div>
            {option(1, gs.b)}
          </div>

          <div className="mt-4 min-h-6 text-center text-sm text-[#d69bb8]">
            {!gs.you
              ? "spectating"
              : gs.revealed
                ? gs.players.length === 1
                  ? "your vote is in"
                  : "everyone voted"
                : gs.voted
                  ? `waiting for ${gs.waiting} more…`
                  : "cast your vote"}
          </div>

          {gs.revealed && gs.you && (
            <button
              className="mx-auto mt-2 block rounded-full bg-gradient-to-br from-[#ff5c8a] to-[#f23d6e] px-6 py-2.5 font-bold text-white transition hover:brightness-110"
              onClick={async () => {
                ensureAudio();
                sndClick();
                try {
                  await post("/activity/wyr/next", { instance, id: user.id });
                } catch {}
              }}
            >
              next question
            </button>
          )}
        </div>
      </div>
    </>
  );
}
