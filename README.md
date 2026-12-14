<p align="center">
  <img src="icon.svg" width="120" alt="VERSE Connect">
</p>

<h1 align="center">VERSE Connect</h1>

<p align="center">
  <strong>Passive Star Citizen companion for VERSE-TRADE.</strong><br>
  <em>Pasivní společník Star Citizen pro VERSE-TRADE.</em>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT">
  <img src="https://img.shields.io/badge/platform-Windows-0078D4.svg" alt="Windows">
  <img src="https://img.shields.io/badge/Go-1.23-00ADD8.svg" alt="Go">
  <img src="https://img.shields.io/badge/UI-CZ-0E7C86.svg" alt="UI CZ">
</p>

<p align="center"><a href="#english">English</a> · <a href="#česky">Česky</a> · <a href="https://hondrazlab.fun">🌐 Website / Web</a> · <a href="https://discord.gg/Asq8dr9Zqz">💬 Discord</a></p>

---

## English

VERSE Connect watches your Star Citizen `Game.log` and tells your
[VERSE-TRADE](https://github.com/Hondraz/VERSE-TRADE) server what is
happening in game, so the server can advance your active trade mission
by itself.

| It recognizes | How |
|---|---|
| 🚀 Your ship | ship codes in the log, shown as e.g. Drake Ironclad |
| 📍 Location and jump target | internal codes mapped to human station names, e.g. `RR_MIC_L5` → MIC-L5 · Modern Icarus Station |
| 📦 Commodity bought | commodity, quantity in SCU and total price |
| 💰 Commodity sold | commodity, quantity in SCU and total price |
| 🎯 Contracts | accepted / finished |
| 📴 Offline queue | events wait on disk while the server is unreachable |
| 🔄 Self-update | checks GitHub Releases, verifies SHA-256, installs itself |

Everything is shown in plain language, never as internal codes.
Location names cover Stanton, Pyro and Nyx: cities, orbital stations,
all ARC/CRU/HUR/MIC Lagrange stations, Pyro stations and gateways.

### Install

1. Download `VERSE-Connect-Setup.exe` from
   [Releases](https://github.com/Hondraz/VERSE-Connect/releases) and run
   it. It installs per user (no admin rights), creates Start menu and
   optional desktop shortcuts, can start with Windows, and uninstalls
   cleanly from Windows Settings. A portable `VERSE-Connect.exe` is
   published next to it if you prefer no installer.
2. Run it, open **Nastavení** (Settings).
3. Enter your VERSE-TRADE server address, the path to `Game.log`
   (usually `...\StarCitizen\LIVE\Game.log`) and the pairing token
   from your server's `/connect/` page.
4. Click **Uložit / spárovat**. Done — trades now advance your mission.

Updates install automatically by default; untick
**Automatická instalace** to install manually. Each release exe is
verified against its published SHA-256 before installation. A signed
release ZIP channel for VERSE-TRADE servers is built in as well
(**Podepsat release ZIP** button, RSA-signed manifest).

### Build from source

```powershell
go build -ldflags "-H windowsgui" -o VERSE-Connect.exe ./cmd/verse-connect
go test ./...
```

The installer is an Inno Setup script in `installer/`; the release
workflow builds `VERSE-Connect-Setup.exe` next to the portable exe.

Logic (parser, queue, client, updater) builds and tests on Linux too;
only the window is Windows-only.

### Privacy

The client only reads `Game.log` locally and sends recognized events
to the server you configure. No telemetry, no fixed server address.
The pairing token stays in your user profile.

## Česky

VERSE Connect sleduje `Game.log` ze Star Citizen a posílá vašemu
serveru [VERSE-TRADE](https://github.com/Hondraz/VERSE-TRADE), co se
ve hře děje, takže server sám posunuje aktivní obchodní misi.

| Pozná | Jak |
|---|---|
| 🚀 Vaši loď | kódy lodí v logu, zobrazené třeba jako Drake Ironclad |
| 📍 Lokalitu a cíl skoku | interní kódy převedené na lidské názvy stanic, např. `RR_MIC_L5` → MIC-L5 · Modern Icarus Station |
| 📦 Nakoupenou komoditu | komodita, množství v SCU a celková cena |
| 💰 Prodanou komoditu | komodita, množství v SCU a celková cena |
| 🎯 Kontrakty | přijetí / ukončení |
| 📴 Frontu při výpadku | události čekají na disku, dokud server neodpovídá |
| 🔄 Samoaktualizaci | kontroluje GitHub Releases, ověří SHA-256 a nainstaluje se sám |

Vše se zobrazuje v lidské řeči, nikdy jako interní kódy. Názvy
lokalit pokrývají Stanton, Pyro i Nyx: města, orbitální stanice,
všechny L stanice ARC/CRU/HUR/MIC, stanice v Pyru a gatewaye.

### Instalace

1. Stáhněte `VERSE-Connect-Setup.exe` z
   [Releases](https://github.com/Hondraz/VERSE-Connect/releases) a
   spusťte ho. Instaluje se jen pro vašeho uživatele (bez práv
   správce), vytvoří zástupce v nabídce Start a volitelně na ploše,
   umí se spouštět s Windows a jde odinstalovat z Nastavení Windows.
   Vedle něj je i přenosné `VERSE-Connect.exe`, pokud instalátor
   nechcete.
2. Spusťte ho a otevřete **Nastavení**.
3. Zadejte adresu svého VERSE-TRADE serveru, cestu ke `Game.log`
   (obvykle `...\StarCitizen\LIVE\Game.log`) a párovací token ze
   stránky `/connect/` na vašem serveru.
4. Klikněte **Uložit / spárovat**. Hotovo — obchody posunují misi.

Aktualizace se ve výchozím nastavení instalují samy; odškrtněte
**Automatická instalace** pro ruční instalaci. Každé vydané exe se
před instalací ověří proti publikovanému SHA-256. Vestavěný je i
kanál podepsaného release ZIPu pro VERSE-TRADE servery (tlačítko
**Podepsat release ZIP**, RSA podpis manifestu).

### Sestavení ze zdroje

```powershell
go build -ldflags "-H windowsgui" -o VERSE-Connect.exe ./cmd/verse-connect
go test ./...
```

Instalátor je Inno Setup skript v `installer/`; release workflow
staví `VERSE-Connect-Setup.exe` vedle přenosného exe.

Logika (parser, fronta, klient, updater) jde sestavit a testovat i
na Linuxu; jen okno je pouze pro Windows.

### Soukromí

Klient čte `Game.log` jen lokálně a posílá rozpoznané události na
server, který nastavíte. Žádná telemetrie, žádná pevná adresa
serveru. Párovací token zůstává ve vašem uživatelském profilu.

---

<p align="center">MIT license · Unofficial fan project, not affiliated with Cloud Imperium Games.</p>
