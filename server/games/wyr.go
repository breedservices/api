package games

import (
	"log"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type wyrPair struct {
	A string `json:"a"`
	B string `json:"b"`
}

var wyrPrompts = []wyrPair{
	{"have unlimited money", "have unlimited time"},
	{"always be 10 minutes late", "always be 20 minutes early"},
	{"fight 100 duck-sized horses", "one horse-sized duck"},
	{"never use a phone again", "never use a computer again"},
	{"live without music", "live without movies"},
	{"be able to fly slowly", "teleport but only once a day"},
	{"always speak in rhymes", "always speak in questions"},
	{"eat the same meal forever", "never eat your favourite food again"},
	{"know how you die", "know when you die"},
	{"be the funniest person in the room", "the smartest person in the room"},
	{"have a pet dragon", "a pet dinosaur"},
	{"never sleep again", "never dream again"},
	{"lose all your memories", "keep all your worst ones"},
	{"be famous for one embarrassing thing", "unknown but rich"},
	{"always have wifi", "always have snacks"},
	{"be 2 hours late to everything", "be rude to everyone"},
	{"live in the past", "live in the future"},
	{"only whisper", "only shout"},
	{"have fingers as long as legs", "legs as short as fingers"},
	{"restart life at 10 with current memories", "live this one to 200"},
	{"never lose a game", "never be bored"},
	{"be able to talk to animals", "speak every human language"},
	{"delete one year of your life", "relive one year forever"},
	{"always win arguments", "always be right"},
	{"have a rewind button for your life", "a pause button"},
	{"be invisible for a day", "freeze time for an hour"},
	{"read minds", "see one minute into the future"},
	{"never be hungry again", "never need sleep again"},
	{"live in a treehouse", "live on a boat"},
	{"have no internet for a month", "no friends for a month"},
	{"be a great cook", "be a great musician"},
	{"always have exact change", "always find parking"},
	{"lose your sense of smell", "lose your sense of taste"},
	{"be able to breathe underwater", "survive in space"},
	{"own every game ever made", "every book ever written"},
	{"have a personal chef", "a personal trainer"},
	{"be 7 feet tall", "3 feet tall"},
	{"never age past 25", "age normally but stay healthy"},
	{"speak to your younger self", "meet your future self"},
	{"be the best at one thing", "good at everything"},
	{"always know the time", "always know where you are"},
	{"have a photographic memory", "forget anything on command"},
	{"win the lottery once", "get $1000 every day"},
	{"be a morning person", "a night owl"},
	{"have a dog that talks", "a cat that does your taxes"},
	{"never wait in line again", "never hit traffic again"},
	{"eat only sweet food", "only savoury food"},
	{"be able to shapeshift", "be able to clone yourself"},
	{"live in a city forever", "the countryside forever"},
	{"have no phone for a week", "no shower for a week"},
	{"be famous on the internet", "famous in your town"},
	{"always be the driver", "always be the passenger"},
	{"have a robot butler", "a robot best friend"},
	{"skip the next 10 years", "repeat the last 10"},
	{"be able to jump 50 feet", "run 100 mph"},
	{"never lose your keys again", "never lose your wallet"},
	{"have perfect skin", "perfect hair"},
	{"be a superhero with a boring power", "a villain with a great power"},
	{"watch any movie before release", "listen to any album before release"},
	{"have unlimited cloud storage", "unlimited phone battery"},
	{"travel to one country for a year", "ten countries for a month each"},
	{"always be warm", "always be cool"},
	{"be immune to hangovers", "immune to caffeine crashes"},
	{"know every language", "play every instrument"},
	{"be the funniest in your family", "the tallest"},
	{"have a house that cleans itself", "a car that drives itself"},
	{"never get sick", "never get injured"},
	{"live without a mirror for a year", "without a clock for a year"},
	{"have a tail", "wings"},
	{"be able to eat anything without gaining weight", "sleep 4 hours and feel rested"},
	{"have a million fans", "ten close friends"},
	{"be able to teleport home only", "teleport anywhere but once a week"},
	{"always be 5 minutes away from your destination", "always 5 minutes late"},
	{"own a private island", "a private jet"},
	{"be a genius but lazy", "average but hardworking"},
	{"never make a mistake", "never regret one"},
	{"have a perfect day forever", "a normal life with surprises"},
	{"be able to change one law", "one world record"},
	{"meet any historical figure", "any fictional character"},
	{"have a time machine that only goes back", "only goes forward"},
	{"always be the smartest in the room", "the kindest"},
	{"lose all your money", "all your friends"},
	{"have a job you love that pays little", "one you hate that pays a lot"},
	{"be able to talk to plants", "talk to machines"},
	{"live with no regrets", "no bad memories"},
	{"always tell the truth", "never be lied to"},
	{"be a great dancer", "a great singer"},
	{"have a pet that understands you", "a friend that always does"},
	{"never be tired again", "never be bored again"},
	{"have a giant library", "a giant arcade"},
	{"be able to fly but only at walking speed", "run at 100 mph but only on roads"},
	{"always have a good hair day", "always have a good mood"},
	{"be stuck in a elevator with your favourite celebrity", "your worst enemy"},
	{"eat the best pizza ever once", "good pizza forever"},
	{"have an extra hour every day", "an extra day every month"},
	{"be a pro at every sport", "at every video game"},
	{"always get the last slice", "always get the window seat"},
	{"be able to pause reality for 10 seconds a day", "fast forward 10 minutes a day"},
	{"have a personal theme song", "a personal laugh track"},
	{"be the main character of a sitcom", "a documentary"},
	{"live in your favourite game", "your favourite movie"},
	{"have everyone remember your name", "remember everyone's name"},
	{"be able to fix anything", "build anything"},
	{"skip winter forever", "skip summer forever"},
	{"always be early", "always be calm"},
	{"have a voice like an angel", "dance like nobody's watching"},
	{"own a dragon that is tiny", "a hamster that is giant"},
	{"be able to understand babies", "animals"},
	{"never need glasses", "never need braces"},
	{"be the first person on Mars", "the last person on Earth"},
	{"have a perfect memory of every book", "every conversation"},
	{"always have the right answer", "always have the right question"},
	{"be famous for a meme", "a song"},
	{"have a second chance at anything", "a warning before mistakes"},
	{"be able to eat rocks safely", "drink seawater safely"},
	{"live in the 80s for a year", "the 3000s for a week"},
	{"have no sense of time", "no sense of direction"},
	{"be able to talk your way out of anything", "fight your way out of anything"},
	{"always have someone to talk to", "always have something to do"},
	{"have a perfect house but no car", "a perfect car but no house"},
	{"be a cat for a day", "a bird for a day"},
	{"have a million dollars now", "a thousand dollars a month forever"},
	{"be able to give one person perfect health", "perfect happiness"},
	{"never lose a bet", "never lose a friend"},
	{"have a green thumb", "a golden touch"},
	{"be able to climb anything", "swim anywhere"},
	{"always have a plan", "always have a backup plan"},
	{"live where it is always sunny", "always snowy"},
	{"have no ads ever again", "no pop-ups ever again"},
	{"be able to see in the dark", "function without sleep"},
	{"have the perfect comeback", "the perfect opening line"},
	{"be a genius at math", "at languages"},
	{"never get a cold", "never get a headache"},
	{"have a magic wallet", "a magic backpack"},
	{"be able to hold your breath for an hour", "stay awake for a week"},
	{"watch your favourite show again for the first time", "know how it ends"},
	{"be the best player on a bad team", "the worst on a great team"},
	{"have one wish", "three wishes with a catch"},
	{"always know what to say", "always know when to stay quiet"},
	{"be able to make anyone laugh", "anyone trust you"},
	{"have a pet rock that talks", "a plant that sings"},
	{"be born again with the same brain", "a new brain"},
	{"always have perfect timing", "perfect aim"},
	{"be able to stop one bad thing in the world", "start one good thing"},
	{"never be misunderstood", "never misunderstand"},
	{"have infinite patience", "infinite energy"},
	{"live in a world with magic", "a world with better tech"},
	{"be a great artist", "a great writer"},
	{"have no homework ever again", "no meetings ever again"},
	{"always get free food", "free travel"},
	{"be able to nap anywhere", "sleep instantly at night"},
	{"have a perfect day with no memory of it", "a bad day you never forget"},
	{"always be the tallest", "always be the fastest"},
	{"only eat pizza forever", "never eat pizza again"},
	{"have a pet penguin", "have a pet otter"},
	{"live in a castle", "live in a lighthouse"},
	{"be a pirate", "be a knight"},
	{"have super strength", "have super speed"},
	{"talk to your past self once", "talk to your future self once"},
	{"forget one year", "remember every dream"},
	{"never do laundry", "never do dishes"},
	{"always have a full battery", "always have full signal"},
	{"own a horse", "own a motorcycle"},
	{"be a famous chef", "be a famous athlete"},
	{"live without cheese", "live without chocolate"},
	{"have a robot vacuum that never breaks", "have a dishwasher that never breaks"},
	{"be 10 years old again for a week", "be 60 for a week"},
	{"know every song ever made", "know every movie ever made"},
	{"have a garden that never dies", "have a fridge that never empties"},
	{"be able to draw perfectly", "sing perfectly"},
	{"have a tail that wags", "have ears that move"},
	{"sleep like a baby anywhere", "never have a nightmare"},
	{"always win board games", "always win card games"},
	{"have a personal barber", "have a personal tailor"},
	{"never be sunburned", "never be mosquito-bitten"},
	{"eat spicy food forever", "never eat spicy food again"},
	{"have a hot tub", "have a sauna"},
	{"own a bookstore", "own an arcade"},
	{"be a lion tamer", "be a shark diver"},
	{"live in Japan", "live in Italy"},
	{"have free flights for life", "have free hotels for life"},
	{"be able to whistle any song", "beatbox well"},
	{"know the ending of every movie", "never be spoiled again"},
	{"be exactly on time", "always be an hour early"},
	{"have no allergies", "have no headaches"},
	{"speak in a British accent", "speak in an Australian accent"},
	{"have a butler", "have a chauffeur"},
	{"be a great photographer", "be a great painter"},
	{"never get a paper cut", "never stub your toe"},
	{"have an infinite playlist", "have an infinite library"},
	{"be able to hold a note forever", "never run out of breath"},
	{"own a vineyard", "own a brewery"},
	{"be famous for kindness", "be famous for bravery"},
	{"have a pet snake", "have a pet spider"},
	{"eat breakfast for dinner forever", "eat dinner for breakfast forever"},
	{"have a walk-in wardrobe", "have a home cinema"},
	{"be a wizard", "be a superhero"},
	{"live on Mars", "live on the Moon"},
	{"have a flying car", "have a boat that flies"},
	{"know what dogs think", "know what cats think"},
	{"never be cold", "never be hot"},
	{"have a perfect memory for names", "have a perfect memory for faces"},
	{"always have exact cash", "always have exact directions"},
	{"swim like a fish", "climb like a monkey"},
	{"be able to fix any car", "fix any computer"},
	{"have a beard forever", "never grow one"},
	{"own every sneaker", "own every hoodie"},
	{"be a great listener", "be a great storyteller"},
	{"have a treehouse", "have an underground bunker"},
	{"be able to talk to ghosts", "talk to aliens"},
	{"have a chef and a cleaner", "have a driver and a gardener"},
	{"never lose your phone", "never lose your temper"},
	{"be stuck in a rom-com", "be stuck in a horror movie"},
	{"have a magic pencil", "have a magic eraser"},
	{"eat one giant meal a day", "eat many tiny meals a day"},
	{"have a second brain", "have a second heart"},
	{"be able to levitate an inch", "jump 20 feet"},
	{"live in a world without music", "live in a world without color"},
	{"have a pet that can talk", "have a friend that can fly"},
	{"be the best liar", "be the best truth-teller"},
	{"own a submarine", "own a hot air balloon"},
	{"have no ads on the internet", "have no passwords"},
	{"be able to pause any conversation", "rewind any conversation"},
	{"eat sweets without sugar", "eat salt without sodium"},
	{"have a perfect sleep schedule", "have a perfect diet"},
	{"live next to a beach", "live in the mountains"},
	{"have a room full of plants", "have a room full of books"},
	{"ice skate perfectly", "snowboard perfectly"},
	{"have a personal photographer", "have a personal videographer"},
	{"never wait for a bus", "never wait for food"},
	{"be a great debater", "be a great diplomat"},
	{"have an elephant as a pet", "have a giraffe as a pet"},
	{"wear one outfit forever", "never wear the same outfit twice"},
	{"eat only raw food", "eat only cooked food"},
	{"be able to see UV light", "hear ultrasound"},
	{"have a home that is always clean", "have a home that always smells amazing"},
	{"be 20 years older for a day", "be 20 years younger for a day"},
	{"have a robot dog", "have a real dog that lives forever"},
	{"never lose a sock", "never lose a charger"},
	{"be able to juggle anything", "balance anything"},
	{"be famous in one country", "be unknown in all"},
	{"have a lifetime supply of coffee", "have a lifetime supply of tea"},
	{"read 1000 words a minute", "write 100 words a minute"},
	{"live in a tiny home", "live in a huge mansion alone"},
	{"have a shower that sings", "have a bed that massages"},
	{"hold your breath for 10 minutes", "run a 4 minute mile"},
	{"have an orchestra follow you", "have a laugh track follow you"},
	{"eat the world's best burger once", "eat good burgers forever"},
	{"have no fingerprints", "have no shadow"},
	{"be able to speak to the dead", "speak to the unborn"},
	{"always be comfortable", "always be entertained"},
	{"have a peg leg", "have a hook hand"},
	{"be a dragon rider", "be a giant rider"},
	{"own a theme park", "own a zoo"},
	{"have a photographic taste memory", "have a photographic smell memory"},
	{"be able to eat metal", "be able to eat wood"},
	{"live in a video game for a year", "live in a cartoon for a year"},
	{"have a cape that works", "have boots that fly"},
	{"never sneeze again", "never hiccup again"},
	{"have a voice in your head that helps", "have one that sings"},
	{"be a genius inventor", "be a genius artist"},
	{"have a million followers", "have a million dollars"},
	{"be able to grow any plant", "cook any dish"},
	{"have a pet rock that moves", "have a plant that talks"},
	{"eat at a new restaurant every day", "eat at the same one forever"},
	{"have a job you can do from bed", "have a job you can do from anywhere"},
	{"sleep 2 hours a night", "need 12 hours a night"},
	{"live in a tree village", "live in an underground city"},
	{"have a time-stop watch for 1 minute a day", "have invisibility for 1 minute a day"},
	{"be able to fix any relationship", "fix any society"},
	{"have a perfect garden", "have a perfect kitchen"},
	{"be a cat for a week", "be a dog for a week"},
	{"have an endless wardrobe", "have endless gadgets"},
	{"know every secret of the universe", "know every secret of people"},
	{"eat a lemon like an apple", "eat an onion like an apple"},
	{"have a personal comedian", "have a personal DJ"},
	{"surf any wave", "ski any slope"},
	{"live in a house made of glass", "live in a house made of metal"},
	{"have a 5 cm tall elephant", "have a 5 m tall hamster"},
	{"teleport only to places you have been", "teleport only to places you have seen"},
	{"always be the youngest in the room", "always be the oldest in the room"},
	{"have a hoverboard", "have a jetpack"},
	{"have a library card to every library", "have a museum pass to every museum"},
	{"never have a flat tire", "never have a dead battery"},
	{"be able to taste colors", "see sounds"},
	{"have a personal oracle", "have a personal jester"},
	{"eat only food you cook", "eat only food others cook"},
	{"live with 10 dogs", "live with 10 cats"},
	{"understand math instantly", "understand music instantly"},
	{"have a perfect day once a month", "have a good day every day"},
	{"always know the truth", "always be believed"},
	{"have a tattoo that changes", "have hair that changes color"},
	{"be able to breathe fire", "freeze things"},
	{"live in a submarine", "live in a spaceship"},
	{"have a friend who is a robot", "have a friend who is an alien"},
	{"eat the spiciest pepper", "eat the sourest candy"},
	{"dance like Michael Jackson", "sing like Freddie Mercury"},
	{"have a house with a slide", "have a trampoline floor"},
	{"never have to shave", "never have to cut your nails"},
	{"be able to speak to your pet", "speak to your house"},
	{"have a fountain of youth", "have a fountain of chocolate"},
	{"be the smartest for a day", "be the richest for a day"},
	{"live in a world with no lies", "live in a world with no secrets"},
	{"eat one thing forever", "drink one thing forever"},
	{"have a personal island", "have a personal mountain"},
	{"have a friendly pet dragon", "have a T-rex that listens"},
	{"fly only at night", "fly only underwater"},
	{"have a perfect smile", "have perfect eyesight"},
	{"eat dessert first forever", "never eat dessert again"},
	{"have walls of screens", "have walls of aquariums"},
	{"code anything instantly", "build anything instantly"},
	{"live without your phone for a year", "live without social media forever"},
	{"have a magic mirror that answers", "have a magic map that shows anything"},
	{"be a professional gamer", "be a professional streamer"},
	{"have a chef who only makes your favorite meal", "have a chef who makes new meals"},
	{"never have a bad hair day", "never take a bad photo"},
	{"stop time while you sleep", "never need sleep"},
	{"have a personal elevator", "have a personal slide"},
	{"be a superhero in your city", "be a villain in another"},
	{"have a pen that writes anything you think", "have a keyboard that types what you mean"},
	{"eat pizza with pineapple forever", "never eat pineapple again"},
	{"have a pet that lives 100 years", "have a plant that lives 1000"},
	{"be able to make anyone forgive you", "make anyone forget you"},
	{"have a motorcycle that flies", "have a car that swims"},
	{"talk to trees", "talk to rivers"},
	{"own every instrument", "own every console"},
	{"eat a ghost pepper whole", "eat a raw onion whole"},
	{"have a pet ferret", "have a pet hedgehog"},
	{"live in a van", "live on a tiny boat"},
	{"see through walls", "hear through walls"},
	{"have a wardrobe that picks your outfit", "have a fridge that picks your meal"},
	{"be a great actor", "be a great director"},
	{"never have a rainy day", "never have a boring day"},
	{"have a personal hot air balloon", "have a personal submarine"},
	{"do a backflip", "do a split"},
	{"eat only street food", "eat only fine dining"},
	{"be a diplomat", "be a scientist"},
	{"change your voice", "change your face"},
	{"have a bed that folds into the wall", "have a desk that folds into the wall"},
	{"never miss a delivery", "never miss an appointment"},
	{"have a tiger cub", "have a bear cub"},
	{"be a pro skater", "be a pro BMX rider"},
	{"live in a cabin in the woods", "live in a loft in the city"},
	{"have a lifetime pass to every concert", "have a lifetime pass to every sports game"},
	{"fix any argument", "fix any bug"},
	{"eat a sandwich with everything", "eat a soup with everything"},
	{"have a parrot that repeats secrets", "have a crow that collects money"},
	{"sleep standing up", "eat while sleeping"},
	{"have a magic wallet that never empties", "have a magic bag that holds anything"},
	{"speak in any accent", "speak in any dialect"},
	{"own a coffee shop", "own a bar"},
	{"eat breakfast for every meal", "never eat breakfast"},
	{"hold a world record in one thing", "be a jack of all trades"},
	{"have a ghost roommate", "have an alien roommate"},
	{"have a garden that grows money", "have a tree that grows pizza"},
	{"control the weather on weekends only", "control the weather one day a week"},
	{"have a personal stylist", "have a personal chef"},
	{"never have a hangover", "never get a sunburn"},
	{"be a great poker player", "be a great chess player"},
	{"eat a burger made of cake", "eat a cake made of burger"},
	{"have a robot that does chores", "have a robot that does homework"},
	{"run on water", "climb walls"},
	{"live on a farm", "live in a skyscraper"},
	{"have a pet that can drive", "have a car that can talk"},
	{"read minds of friends only", "read minds of strangers only"},
	{"have a perfect excuse for anything", "have a perfect alibi for anything"},
	{"eat only food from your country", "eat only food from everywhere else"},
	{"have a lifetime supply of socks", "have a lifetime supply of underwear"},
	{"be a famous YouTuber", "be a famous musician"},
	{"have a tree that grows your favourite fruit", "have a tree that grows your favourite snack"},
	{"time travel only to your birthdays", "time travel only to your favourite year"},
	{"have a pet that speaks one language", "speak all animal languages"},
	{"live without movies for a year", "live without games for a year"},
	{"have a room that changes theme", "have furniture that rearranges itself"},
	{"always find a parking spot", "always find a seat"},
	{"eat a tablespoon of hot sauce", "eat a tablespoon of wasabi"},
	{"own a rocket", "own a helicopter"},
	{"be a great cook", "be a great baker"},
	{"have a snow day every week", "have a beach day every week"},
	{"wear only black", "wear only white"},
	{"breathe in space", "breathe in lava"},
	{"have a personal fountain", "have a personal waterfall"},
	{"eat a whole cake alone", "eat a whole pizza alone"},
	{"talk to your future kids", "talk to your past parents"},
	{"own a farm", "own a factory"},
	{"have a pet that never dies", "have a plant that never dies"},
	{"instantly learn a skill by watching it", "instantly learn a skill by reading it"},
	{"live in a house on a cliff", "live in a house in a forest"},
	{"turn into water", "turn into air"},
	{"eat sweet popcorn forever", "eat salty popcorn forever"},
	{"be a game tester", "be a movie critic"},
	{"see in the dark", "see through fog"},
	{"own every LEGO set", "own every board game"},
	{"live where everyone tells the truth", "live where nobody does"},
	{"have a personal train car", "have a personal plane"},
	{"make any food appear", "make any drink appear"},
	{"never have cold hands", "never have cold feet"},
	{"be a great magician", "be a great escape artist"},
	{"eat a raw egg", "eat a raw fish"},
	{"have a robot that cleans and cooks", "have a robot that also does laundry"},
	{"talk with anyone", "be invisible in any conversation"},
	{"live 100 years in the past", "live 100 years in the future"},
	{"have a pet squirrel", "have a pet raccoon"},
	{"do any puzzle instantly", "do any trivia instantly"},
	{"own a cinema", "own a bowling alley"},
	{"have lifetime free coffee", "have lifetime free laundry"},
	{"jump into photos", "jump into paintings"},
	{"have a voice that calms anyone", "have a voice that commands anyone"},
	{"eat a giant cookie", "eat a giant brownie"},
	{"see 10 minutes ahead", "see 10 years ahead"},
	{"own a vineyard", "own an orchard"},
	{"live in a dome", "live in a cave"},
	{"have a pet octopus", "have a pet seahorse"},
	{"fix any broken heart", "fix any broken bone"},
	{"eat only green food", "eat only orange food"},
	{"be a personal historian", "be a personal futurist"},
	{"eat the same dessert forever", "never eat dessert"},
	{"be a stand-up comedian", "be a clown"},
	{"change one thing in your past", "see one thing in your future"},
	{"own a bookstore that never closes", "own a cafe that never closes"},
	{"have a pet that can cook", "have a friend that can cook"},
	{"fly a plane", "sail a boat"},
	{"eat a pickle sandwich", "eat a peanut butter pickle sandwich"},
	{"have a golden bathroom", "have a marble kitchen"},
	{"talk to your mirror", "talk to your shadow"},
	{"have a perfect first date", "have a perfect last date"},
	{"live in a windmill", "live in a train car"},
	{"shrink anything", "grow anything"},
	{"eat a spoonful of cinnamon", "eat a spoonful of wasabi"},
	{"be a park ranger", "be a tour guide"},
	{"understand your pets", "understand your plants"},
	{"own a hot spring", "own a waterfall"},
	{"eat only finger food", "eat only soup"},
	{"have a bed that makes breakfast", "have a shower that does laundry"},
	{"solve any riddle", "solve any maze"},
	{"live in a city with no cars", "live in a city with no people"},
	{"have a pet peacock", "have a pet flamingo"},
	{"be a great pilot", "be a great driver"},
	{"eat a whole lemon raw", "eat a whole garlic raw"},
	{"have a personal aquarium", "have a personal planetarium"},
	{"do any magic trick", "do any card trick"},
	{"own a ski lodge", "own a beach house"},
	{"eat a burger with 10 patties", "eat a pizza with 10 toppings"},
	{"have a lifetime supply of pens", "have a lifetime supply of paper"},
	{"see your stats in real life", "see everyone else's stats"},
	{"remember your whole childhood", "remember none of it"},
	{"live in a treehouse with wifi", "live in a mansion without wifi"},
	{"turn into a bird", "turn into a fish"},
	{"eat only spicy food forever", "eat only sour food forever"},
	{"be a DJ", "be an artist"},
	{"own a flower shop", "own a tattoo shop"},
	{"eat a whole watermelon", "eat a whole pumpkin"},
	{"have a pillow that never gets warm", "have sheets that never wrinkle"},
	{"draw your dreams", "record your dreams"},
	{"have a pet that can read", "have a friend that reads minds"},
	{"be a great swimmer", "be a great runner"},
	{"eat a hot dog with ice cream", "eat ice cream with hot sauce"},
	{"live in a castle with a dragon", "live in a submarine with a shark"},
	{"make anything funny", "make anything scary"},
	{"own a candy store", "own a toy store"},
	{"eat a sandwich with cereal", "eat cereal with a sandwich"},
	{"have a lifetime supply of sunscreen", "have a lifetime supply of bug spray"},
	{"see the future one second ahead", "see the past 100 years"},
	{"have a perfect handshake", "have perfect posture"},
	{"eat a car", "eat a house"},
	{"live in a world with flying cars", "live in a world with teleporters"},
	{"control one element", "control machines"},
	{"eat only fruit", "eat only vegetables"},
	{"be a chef in space", "be a farmer on Mars"},
	{"read 10 books at once", "write 10 books at once"},
	{"have a private cinema", "have a private gym"},
	{"eat pizza with no cheese", "eat pizza with no sauce"},
	{"have a pet bee", "have a pet butterfly"},
	{"talk to the moon", "talk to the sun"},
	{"have a house with no doors", "have a house with no windows"},
	{"be a great teacher", "be a great student"},
	{"eat a bowl of nails", "eat a bowl of hair"},
	{"live in a hobbit house", "live in a houseboat"},
	{"change the past by one minute", "change the future by one minute"},
	{"own a vineyard with a lake", "own a farm with a river"},
	{"eat the hottest curry", "eat the coldest ice cream"},
	{"have a lifetime museum pass", "have a lifetime library pass"},
	{"hold a note forever", "remember everything"},
	{"have a pet that sings", "have a pet that dances"},
	{"be a great cook", "be a fast eater"},
	{"own a lighthouse", "own a treehouse"},
	{"eat only cereal", "eat only toast"},
	{"own a jet", "own a yacht"},
	{"pause your own aging", "reverse your own aging"},
	{"know all human history", "know all future history"},
	{"have a pet that grows money", "have a plant that grows food"},
	{"wear sunglasses forever", "wear gloves forever"},
	{"eat a raw potato", "eat a raw mushroom"},
	{"have a job testing beds", "have a job testing food"},
	{"live with no furniture", "live with no kitchen"},
	{"have a personal cloud", "have a personal sun"},
	{"turn off pain", "turn off boredom"},
	{"speak only in emojis for a day", "speak only in song lyrics for a day"},
	{"have a hat that gives answers", "have shoes that find things"},
	{"eat only canned food", "eat only frozen food"},
	{"own a ski shop", "own a surf shop"},
	{"always be the first to know", "always be the last to know"},
	{"have a pet that cleans", "have a house that cleans itself"},
}

type wyrGame struct {
	players    []tttPlayer
	prompt     int
	used       map[int]bool
	votes      map[string]int
	round      int
	revealed   bool
	finishedAt time.Time
}

func pickPrompt(g *wyrGame) int {
	if g.used == nil {
		g.used = map[int]bool{}
	}
	if len(g.used) >= len(wyrPrompts) {
		g.used = map[int]bool{}
	}
	for {
		i := rand.Intn(len(wyrPrompts))
		if !g.used[i] {
			g.used[i] = true
			return i
		}
	}
}

var (
	wyrMu    sync.Mutex
	wyrGames = map[string]*wyrGame{}
	wyrDirty bool
	wyrTimer *time.Timer
)

func wyrPath() string {
	if p := os.Getenv("WYR_FILE"); p != "" {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exe), "wyr.json")
	}
	return "wyr.json"
}

type wyrSave struct {
	Players    []tttPlayer    `json:"players"`
	Prompt     int            `json:"prompt"`
	Used       map[int]bool   `json:"used"`
	Votes      map[string]int `json:"votes"`
	Round      int            `json:"round"`
	Revealed   bool           `json:"revealed"`
	FinishedAt time.Time      `json:"finished_at"`
}

func saveWyrLocked() {
	p := wyrPath()
	out := map[string]wyrSave{}
	for id, g := range wyrGames {
		out[id] = wyrSave{
			Players: g.players, Prompt: g.prompt, Used: g.used, Votes: g.votes,
			Round: g.round, Revealed: g.revealed, FinishedAt: g.finishedAt,
		}
	}
	if err := saveMap(p, out); err != nil {
		log.Printf("games: save %s: %v", p, err)
	}
}

func scheduleWyrSave() {
	wyrDirty = true
	if wyrTimer != nil {
		wyrTimer.Reset(500 * time.Millisecond)
		return
	}
	wyrTimer = time.AfterFunc(500*time.Millisecond, func() {
		wyrMu.Lock()
		defer wyrMu.Unlock()
		wyrTimer = nil
		if !wyrDirty {
			return
		}
		wyrDirty = false
		saveWyrLocked()
	})
}

func sweepWyrLocked() {
	changed := false
	for id, g := range wyrGames {
		g.pruneStale()
		old := g.revealed && !g.finishedAt.IsZero() && time.Since(g.finishedAt) > 10*time.Minute
		if len(g.players) == 0 || old {
			delete(wyrGames, id)
			changed = true
		}
	}
	if changed {
		scheduleWyrSave()
	}
}

func WyrLoad() {
	p := wyrPath()
	acquireSaveLock(p)
	in := loadMap[wyrSave](p)
	wyrMu.Lock()
	defer wyrMu.Unlock()
	for id, s := range in {
		if s.Players == nil {
			s.Players = []tttPlayer{}
		}
		if s.Used == nil {
			s.Used = map[int]bool{}
		}
		if s.Votes == nil {
			s.Votes = map[string]int{}
		}
		if s.Prompt < 0 || s.Prompt >= len(wyrPrompts) {
			s.Prompt = 0
			s.Used = map[int]bool{}
		}
		for pid, v := range s.Votes {
			if v != 0 && v != 1 {
				delete(s.Votes, pid)
			}
		}
		wyrGames[id] = &wyrGame{
			players: s.Players, prompt: s.Prompt, used: s.Used, votes: s.Votes,
			round: s.Round, revealed: s.Revealed, finishedAt: s.FinishedAt,
		}
	}
	sweepWyrLocked()
}

func (g *wyrGame) has(id string) bool {
	for _, p := range g.players {
		if p.ID == id {
			return true
		}
	}
	return false
}

func (g *wyrGame) checkReveal() {
	if len(g.players) >= 1 && len(g.votes) >= len(g.players) && !g.revealed {
		g.revealed = true
		g.finishedAt = time.Now()
	}
}

func (g *wyrGame) snapshot(me string) P {
	players := make([]any, len(g.players))
	for i, p := range g.players {
		players[i] = P{"id": p.ID, "name": p.Name, "avatar": p.Avatar}
	}
	pr := wyrPrompts[g.prompt%len(wyrPrompts)]
	vote, voted := g.votes[me]
	votes := P{}
	counts := []int{0, 0}
	if g.revealed {
		for k, v := range g.votes {
			votes[k] = v
			counts[v]++
		}
	}
	return P{
		"players":  players,
		"you":      g.has(me),
		"a":        pr.A,
		"b":        pr.B,
		"round":    g.round,
		"voted":    voted,
		"vote":     vote,
		"votes":    votes,
		"counts":   counts,
		"revealed": g.revealed,
		"total":    len(g.players),
		"waiting":  len(g.players) - len(g.votes),
	}
}

func (g *wyrGame) pruneStale() {
	if g.revealed {
		return
	}
	kept, dropped := prunePlayers(g.players, time.Now().UnixNano())
	g.players = kept
	if len(dropped) == 0 {
		return
	}
	ids := map[string]bool{}
	for _, p := range kept {
		ids[p.ID] = true
	}
	for id := range g.votes {
		if !ids[id] {
			delete(g.votes, id)
		}
	}
	g.checkReveal()
}

func wyrExisting(instance string) (*wyrGame, bool) {
	g := wyrGames[instance]
	if g == nil {
		return nil, false
	}
	g.pruneStale()
	if len(g.players) == 0 {
		delete(wyrGames, instance)
		scheduleWyrSave()
		return nil, false
	}
	return g, true
}

func wyrGet(instance string) *wyrGame {
	if g, ok := wyrExisting(instance); ok {
		return g
	}
	g := &wyrGame{votes: map[string]int{}, round: 1, players: []tttPlayer{}}
	g.prompt = pickPrompt(g)
	wyrGames[instance] = g
	return g
}

func WyrJoin(w http.ResponseWriter, r *http.Request) {
	id, ok := authID(w, r)
	if !ok {
		return
	}
	p := readP(r)
	inst, name := str(p, "instance"), cleanName(str(p, "name"))
	if inst == "" {
		writeErr(w, 400, "instance required")
		return
	}
	if !validInstance(inst) {
		writeErr(w, 400, "bad instance")
		return
	}
	wyrMu.Lock()
	defer wyrMu.Unlock()
	sweepWyrLocked()
	g := wyrGet(inst)
	avatar := avatarURL(id, str(p, "avatar"))
	if !g.has(id) && len(g.players) < 10 {
		g.players = append(g.players, tttPlayer{ID: id, Name: name, Avatar: avatar, Seen: time.Now().UnixNano()})
		g.checkReveal()
	} else {
		for i := range g.players {
			if g.players[i].ID == id {
				g.players[i].Seen = time.Now().UnixNano()
			}
		}
	}
	scheduleWyrSave()
	writeJSON(w, g.snapshot(id))
}

func WyrState(w http.ResponseWriter, r *http.Request) {
	id, ok := authID(w, r)
	if !ok {
		return
	}
	inst := r.URL.Query().Get("instance")
	if !validInstance(inst) {
		writeErr(w, 400, "bad instance")
		return
	}
	wyrMu.Lock()
	defer wyrMu.Unlock()
	if g := wyrGames[inst]; g != nil {
		for i := range g.players {
			if g.players[i].ID == id {
				g.players[i].Seen = time.Now().UnixNano()
			}
		}
	}
	g, ok := wyrExisting(inst)
	if !ok {
		writeErr(w, 404, "game not found")
		return
	}
	writeJSON(w, g.snapshot(id))
}

func WyrVote(w http.ResponseWriter, r *http.Request) {
	id, ok := authID(w, r)
	if !ok {
		return
	}
	p := readP(r)
	inst, choice := str(p, "instance"), num(p, "choice", -1)
	if !validInstance(inst) {
		writeErr(w, 400, "bad instance")
		return
	}
	wyrMu.Lock()
	defer wyrMu.Unlock()
	g, ok := wyrExisting(inst)
	if !ok {
		writeErr(w, 404, "game not found")
		return
	}
	switch {
	case !g.has(id):
		writeErr(w, 400, "not a player")
		return
	case g.revealed:
		writeErr(w, 400, "round already revealed")
		return
	case choice != 0 && choice != 1:
		writeErr(w, 400, "choice must be 0 or 1")
		return
	}
	if _, ok := g.votes[id]; ok {
		writeErr(w, 400, "already voted")
		return
	}
	g.votes[id] = choice
	for i := range g.players {
		if g.players[i].ID == id {
			g.players[i].Seen = time.Now().UnixNano()
		}
	}
	g.checkReveal()
	scheduleWyrSave()
	writeJSON(w, g.snapshot(id))
}

func WyrNext(w http.ResponseWriter, r *http.Request) {
	id, ok := authID(w, r)
	if !ok {
		return
	}
	p := readP(r)
	inst := str(p, "instance")
	if !validInstance(inst) {
		writeErr(w, 400, "bad instance")
		return
	}
	wyrMu.Lock()
	defer wyrMu.Unlock()
	g, ok := wyrExisting(inst)
	if !ok {
		writeErr(w, 404, "game not found")
		return
	}
	if !g.has(id) {
		writeErr(w, 400, "not a player")
		return
	}
	if !g.revealed {
		writeErr(w, 400, "round not revealed")
		return
	}
	for i := range g.players {
		if g.players[i].ID == id {
			g.players[i].Seen = time.Now().UnixNano()
		}
	}
	g.prompt = pickPrompt(g)
	g.votes = map[string]int{}
	g.round++
	g.revealed = false
	g.finishedAt = time.Time{}
	scheduleWyrSave()
	writeJSON(w, g.snapshot(id))
}
