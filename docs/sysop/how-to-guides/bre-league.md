# Set up your first InterBBS league with Barren Realms Elite

Each participating BBS runs its own copy of Barren Realms Elite (BRE).
The boards exchange game packets between sessions. Choose the transport
your league uses, then follow the same installation steps on every board.

| Transport | Starting a league | Joining a league |
| --- | --- | --- |
| [V3Net](how-to-guides/bre-league.md#v3net) | Host a network and invite subscribers in the wizard. | Subscribe to the hub and get a league invitation. |
| [FTN with binkd](how-to-guides/bre-league.md#ftn-with-binkd) | Build the roster and routes in the wizard and send it to the other boards. | Get the coordinator's roster and set up authenticated mailer links. |

V3Net is experimental. For a traditional BRE league, you can skip V3Net
entirely.

## Before you start

- Obtain a fresh BRE 0.988 distribution with `BRE.EXE`, `BRE.OVR` and
  the complete `GAME/` directory. Wait for your board number before
  unpacking it. The wizard does not download BRE or check its version.
- For automatic installation, use a Unix host with DOSBox Staging available
  as `dosbox` on the editor's PATH, the standard `menus/v3` Doors menu
  and a matching `v3interbbs` executable in the BBS root.
- Use a local filesystem with hard links. Keep the game and spool on that
  filesystem, along with secure inbound if using binkd.
- Back up any existing games and use only trusted peers. BRE packets can
  carry a league reset.

**Skip manual door registration.** At the installation review, **A**
creates the door and scheduled event. An existing door with the same code
can block installation.

Run `./config` from the BBS root. Throughout this guide, **BRE setup**
means **7 Door Programs → 3 InterBBS League Setup → B**. Pressing **B**
selects BRE. The network choices appear on the same screen.

## V3Net

### If you are hosting

1. In **1 System Setup → 2 Server Setup**, enable **V3Net** and
   **V3Net Hub**. Set the hub port (default `8765`) and a data directory
   such as `data/v3net_hub`. Leave **Auto Approve** off for a private network.
2. In **6 ViSiON/3 Networking → 3 Hosted Networks**, press **I** and
   define your network. Save and restart the BBS.
3. Make the hub [reachable over HTTPS](v3net/hub-tls.md). Give the other
   SysOps the network name, hub URL and hub public key through a trusted
   channel. BRE allows plain HTTP only on loopback.
4. The hosting wizard has already subscribed your board to its own
   network at `http://localhost:<port>`. Keep that subscription and do
   not add a second one. After the restart, check its **Hub Key** as in
   step 3 below.
5. As other boards subscribe, open **Hosted Networks**, select the
   network, press **N** for nodes and approve pending participants
   with **A**.

### Subscribe each joining board

1. Get the network name, URL and hub key from the coordinator. Enable
   **V3Net** in **1 → 2 Server Setup**.
   Leave **V3Net Hub** off on a joining board.
2. Open **6 ViSiON/3 Networking → 2 Subscriptions** and press **I**.
   Enter the network name and hub URL, configure the subscription,
   save and restart. Each BBS needs its own node key, generated on first
   start. See [V3Net configuration](v3net/configuration.md).
3. Confirm the subscription is active and compare the saved **Hub Key**
   with the operator's key. Resolve any [pending key change](v3net/configuration.md#hub-signatures)
   before continuing. Save your settings before opening BRE setup.

### Create the roster on the hub

Only the subscribed local hub can do this. A hub supports one private BRE
league. Wait until at least one other board has an active subscription.

1. Open **BRE setup**, highlight the subscription and press **C**.
2. Choose a league number from 1 to 999 and a positive season number.
   The defaults are 777 and 1.
3. The hub is board 1. Use the arrows and **Space** to invite other
   boards. Selection order determines their board numbers.
4. Press **Enter** to review and **S** to save `bre.json` in the hub
   data directory. The running hub reads it on the next request.

### Join on every board, including board 1

Open **BRE setup**, highlight the subscription and press **Enter** or
**J**. The hub supplies the signed roster, league, season and board number.
If refused, ask the coordinator to check both your active subscription
and your invitation on the BRE roster.

Continue to [Install BRE](how-to-guides/bre-league.md#install-bre).

## FTN with binkd

### If you are coordinating a new league

Build the roster in the wizard. You need your own FTN address saved, as
in step 2 of the joining steps below, but no V3Net subscription.

1. Open **BRE setup**, press **F**, highlight the FTN network and press
   **C**. Enter a league number from 1 to 999. Use a distinct number for
   each league sharing a secure inbound directory. Keep the default
   league home, `doors/bre`.
2. Your board is already listed as board 1. Press **A** for each other
   board and enter `board; name; address`, for example
   `2; Pier 7; 21:1/102`. Use full FTN addresses.
3. For direct links between all boards, stop there. For hub routing, edit
   the hub with **E** and list the boards that send everything through it
   as the last field. BRE routes from the roster, so nobody needs a
   `ROUTE.CFG`.
4. Press **Enter** to export `doors/bre/BRNODES.DAT`. Send that file and
   the league number to every SysOp. Exchange connection details and
   session passwords privately with each board you link to directly.
5. The wizard names any board you still need a password-protected binkd
   link for. Add the links, return to this screen and press **Enter**
   to continue to [Install BRE](how-to-guides/bre-league.md#install-bre).

To change the roster later, repeat these steps. Boards keep their
numbers and installed games are updated without a reset. See
[Changing the roster later](v3net/bre.md#changing-the-roster-later).

### Join on every FTN board

1. Obtain your assignment, league number, `BRNODES.DAT`, any `ROUTE.CFG`
   and the list of direct peers from the coordinator. A discussion echo
   alone cannot deliver game packets.
2. Use **4 Echomail Networking → 3 FTN Setup Wizard** for a listed network.
   For a private network, follow the [manual FTN instructions](messages/ftn-echomail.md#step-1-create-ftn-directories).
   Save your local FTN address and password-protected links for every
   next hop.
3. If using the integrated mailer, enable **Binkd Mailer** in **Server
   Setup** and restart. Verify binkd is running and the secure inbound
   and domain outbound directories exist. Keep secure inbound separate
   from ordinary inbound and BRE's `IN/`. Trust every peer sharing it.
4. Put the roster at `doors/bre/BRNODES.DAT` or supply its path when
   prompted. Open **BRE setup**, press **F**, select the FTN network,
   enter the league number and confirm the roster path.
5. The wizard finds your board by matching your FTN address. Check the
   assignment and routes. The wizard leaves your mailer settings alone.

## Install BRE

At the directory prompt, keep the default home **`doors/bre`**. Leave
the wizard open and unpack the game into the numbered folder it shows.
For board 2, the files should look like this before you continue.

```text
doors/bre/
└── drive/
    └── 2/
        ├── BRE.EXE
        ├── BRE.OVR
        ├── GAME/
        └── ...other distribution files
```

Put any FTN `ROUTE.CFG` beside `BRE.EXE`. Keep callers out of the game.
Press **Enter** to review the paths and assignment.

- **A — Automatic installation** runs BRE RESET in a disposable copy,
  declines a league-wide reset, registers the door and enables the
  minute exchange event. If existing DATA blocks installation, preserve
  it and use a fresh directory.
- **S — Files only** leaves game initialization, door registration and
  scheduling to you. Follow the [manual BRE instructions](v3net/bre.md).

Both choices write `board.json` in the BRE home and prepare `BBS.CFG`,
`BRNODES.DAT`, `IN/`, `NET/` and `OUTBOUND/` in the numbered directory.
Only `drive/` belongs inside the DOS mount. Keep the spool and host
configuration outside it.

## Verify a round trip

1. After automatic installation, restart the BBS. Open **BRE setup → D**
   and check `doors/bre`. Alternatively, run the following from the BBS root.

   ```sh
   cd doors/bre
   ../../v3interbbs bre status
   ```

2. Log in as a caller and open **Doors → Games → Barren Realms Elite**.
   Look under **Other** if there is no Games category, or use **Doors → B**
   on a legacy menu. Create a player and send a message to another board
   under **InterPlanetary Ops**. Exit the game.
3. Allow several minute cycles. Ask the other SysOp to check **Play Game**,
   reply and exit. Confirm the reply arrives in your game.

Once the round trip works, press **A** in League Setup to draft an
announcement for your callers or for other SysOps. See
[Announce the league](v3net/bre.md#announce-the-league).

If the message stalls, check the `bre_exchange` event log and spool.
A V3Net receipt confirms staging at the peer. With FTN, look for a
`.dlo` flow and a `GOT` response for the filename in the binkd log.
The in-game reply verifies that both games processed the messages.

The event waits while BRE is busy and runs BRE PLANETARY on the first
idle cycle each local day. Keep just one maintenance schedule. See
[BRE delivery and recovery](v3net/bre.md) for troubleshooting.
