import { useCallback, useEffect, useRef, useState } from "react";
import { DiscordSDK } from "@discord/embedded-app-sdk";
import { exchange, setAccessToken } from "./api";
import TicTacToe from "./games/TicTacToe";
import RockPaperScissors from "./games/RockPaperScissors";
import Hangman from "./games/Hangman";
import MemoryMatch from "./games/MemoryMatch";
import WouldYouRather from "./games/WouldYouRather";
import WordRace from "./games/WordRace";
import { PaperIcon, RockIcon, ScissorsIcon } from "./games/icons";

declare global {
  interface Window {
    CLIENT_ID?: string;
  }
}

type User = { id: string; username: string; avatar?: string };

const CLIENT_ID = window.CLIENT_ID && window.CLIENT_ID !== "__CLIENT_ID__" ? window.CLIENT_ID : "";

const games = [
  { id: "ttt", title: "Tic-Tac-Toe", sub: "2 players · same channel", preview: "ttt", Comp: TicTacToe },
  { id: "rps", title: "Rock-Paper-Scissors", sub: "2 players · best of vibes", preview: "rps", Comp: RockPaperScissors },
  { id: "hangman", title: "Hangman", sub: "one picks, one guesses", preview: "hangman", Comp: Hangman },
  { id: "memory", title: "Memory Match", sub: "2-4 players · flip pairs", preview: "memory", Comp: MemoryMatch },
  { id: "wyr", title: "Would You Rather", sub: "1-10 players · vote", preview: "wyr", Comp: WouldYouRather },
  { id: "wordrace", title: "Word Race", sub: "2-10 players · 5 letter words", preview: "wr", Comp: WordRace },
];

function hideSplash() {
  document.getElementById("splash")?.remove();
}

export default function App() {
  const [err, setErr] = useState("");
  const [user, setUser] = useState<User | null>(null);
  const [view, setView] = useState("home");
  const sdkRef = useRef<DiscordSDK | null>(null);
  const actRef = useRef<any>(null);

  useEffect(() => {
    if (user) hideSplash();
  }, [user]);

  useEffect(() => {
    let alive = true;
    (async () => {
      try {
        if (!CLIENT_ID) throw new Error("set DISCORD_CLIENT_ID on the api server");
        const sdk = new DiscordSDK(CLIENT_ID);
        sdkRef.current = sdk;
        await sdk.ready();
        const authWith = async (scopes: string[]) => {
          const { code } = await sdk.commands.authorize({
            client_id: CLIENT_ID,
            response_type: "code",
            state: "",
            prompt: "none",
            scope: scopes as any,
          });
          const tok = await exchange(code);
          setAccessToken(tok);
          return sdk.commands.authenticate({ access_token: tok });
        };
        let auth: any;
        try {
          auth = await authWith(["identify", "rpc.activities.write"]);
        } catch {
          auth = await authWith(["identify"]);
        }
        if (!auth) throw new Error("authenticate failed");
        if (!alive) return;
        setUser(auth.user);

        const act: any = {
          type: 0,
          details: "Playing breed games",
          state: "In activity",
          buttons: [
            {
              label: "Add breed",
              url:
                "https://discord.com/oauth2/authorize?client_id=" +
                CLIENT_ID +
                "&permissions=8&scope=bot%20applications.commands",
            },
            { label: "breed.rip", url: "https://breed.rip" },
          ],
        };
        actRef.current = act;
        try {
          await sdk.commands.setActivity({ activity: act });
        } catch {}
      } catch (e: any) {
        if (alive) {
          hideSplash();
          setErr(e?.message || String(e));
        }
      }
    })();
    return () => {
      alive = false;
    };
  }, []);

  const setParty = useCallback((n: number, details?: string, state?: string, max = 2) => {
    const sdk = sdkRef.current;
    const act = actRef.current;
    if (!sdk || !act) return;
    if (n > 0 && sdk.instanceId) {
      act.party = { id: sdk.instanceId, size: [n, max] };
    } else {
      delete act.party;
    }
    if (details) act.details = details;
    if (state) act.state = state;
    sdk.commands.setActivity({ activity: act }).catch(() => {});
  }, []);

  if (err) return <div className="px-5 py-8 text-center text-[#f3e3ec]">error: {err}</div>;
  if (!user) return null;

  const avatarUrl = user.avatar
    ? `https://cdn.discordapp.com/avatars/${user.id}/${user.avatar}.png?size=96`
    : "";

  if (view !== "home") {
    const g = games.find((x) => x.id === view);
    if (g) {
      const Comp = g.Comp;
      return (
        <div className="mx-auto flex min-h-dvh w-full max-w-[560px] flex-col px-5 pb-10 pt-6">
          <Comp
            user={user}
            instance={sdkRef.current?.instanceId || "local"}
            onHome={() => setView("home")}
            onParty={setParty}
          />
        </div>
      );
    }
  }

  return (
    <div className="mx-auto flex min-h-dvh w-full max-w-[560px] flex-col px-5 pb-10 pt-6">
      <div className="rise mb-5 flex items-center gap-3.5 rounded-2xl border border-[#452035] bg-[#2b1220]/90 p-3.5">
        {avatarUrl ? (
          <img className="h-[52px] w-[52px] flex-none rounded-full object-cover" src={avatarUrl} alt="" />
        ) : (
          <div className="flex h-[52px] w-[52px] flex-none items-center justify-center rounded-full bg-[#ff5c8a] font-bold text-white">
            {(user.username[0] || "?").toUpperCase()}
          </div>
        )}
        <div className="min-w-0">
          <div className="truncate text-lg font-bold text-[#fff0f6]">{user.username}</div>
        </div>
      </div>

      <div className="rise mb-6 mt-2 text-center">
        <img
          src="/ui/breed.webp"
          alt="breed"
          className="mx-auto h-[88px] w-[88px] rounded-full object-cover shadow-[0_0_34px_rgba(255,92,138,.45)]"
        />
        <h1 className="mt-3 text-[1.7rem] font-bold text-[#fff0f6]">breed games</h1>
        <p className="text-sm text-[#d69bb8]">pick a game, grab a friend in the channel</p>
      </div>

      {games.map((g) => (
        <button
          key={g.id}
          className="rise mb-2 flex w-full items-center gap-3 rounded-2xl border border-[#452035] bg-[#2b1220]/90 px-4 py-4 text-left transition hover:-translate-y-px hover:border-[#ff5c8a]"
          onClick={() => setView(g.id)}
        >
          <span>
            <span className="block text-[1.05rem] font-bold text-[#fff0f6]">{g.title}</span>
            <span className="block text-sm text-[#d69bb8]">{g.sub}</span>
          </span>
          {g.preview === "ttt" && (
            <span className="ml-auto grid flex-none grid-cols-3 gap-1">
              {["X", "", "O", "", "X", "", "O", "", "X"].map((c, i) => (
                <span
                  key={i}
                  className={
                    "flex h-[26px] w-[26px] items-center justify-center rounded-md bg-[#1d0a18] text-sm font-extrabold " +
                    (c === "X" ? "text-[#ff7aa2]" : c === "O" ? "text-[#c4b5fd]" : "")
                  }
                >
                  {c}
                </span>
              ))}
            </span>
          )}
          {g.preview === "rps" && (
            <span className="ml-auto flex flex-none gap-1 text-[#ff7aa2]">
              <RockIcon className="h-5 w-5" />
              <PaperIcon className="h-5 w-5" />
              <ScissorsIcon className="h-5 w-5" />
            </span>
          )}
          {g.preview === "wyr" && (
            <span className="ml-auto flex flex-none items-center gap-1 text-sm font-bold text-[#ff7aa2]">
              <span className="rounded-full bg-[#1d0a18] px-2 py-1">A</span>
              <span className="text-[#9a5f80]">or</span>
              <span className="rounded-full bg-[#1d0a18] px-2 py-1">B</span>
            </span>
          )}
          {g.preview === "wr" && (
            <span className="ml-auto flex flex-none gap-1">
              {["B", "R", "E", "E", "D"].map((c, i) => (
                <span
                  key={i}
                  className={
                    "flex h-6 w-6 items-center justify-center rounded text-xs font-extrabold " +
                    (i === 0 ? "bg-[#1a7f4b] text-white" : i === 2 ? "bg-[#b58b1a] text-white" : "bg-[#3a2a34] text-[#c9b3c0]")
                  }
                >
                  {c}
                </span>
              ))}
            </span>
          )}
          {g.preview === "memory" && (
            <span className="ml-auto grid flex-none grid-cols-2 gap-1 text-sm">
              {["🦊", "🍄", "🌙", "⭐"].map((c) => (
                <span key={c} className="flex h-6 w-6 items-center justify-center rounded bg-[#1d0a18]">{c}</span>
              ))}
            </span>
          )}
          {g.preview === "hangman" && (
            <svg viewBox="0 0 120 120" className="ml-auto h-10 w-10" fill="none" stroke="#d69bb8" strokeWidth="8" strokeLinecap="round" aria-hidden>
              <path d="M20 108h80M40 108V12h44M84 12v16" />
              <circle cx="84" cy="40" r="12" stroke="#ff7aa2" />
              <path d="M84 52v26M84 60l-14 12M84 60l14 12M84 78l-12 18M84 78l12 18" stroke="#ff7aa2" />
            </svg>
          )}
        </button>
      ))}

      <div className="mt-auto pt-10 text-center text-[.82rem] text-[#9a5f80]">
        both players join the same activity in this channel
      </div>
    </div>
  );
}
