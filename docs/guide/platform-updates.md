> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Updates of the platform itself

How the platform updates, how to put that off or have it sooner, and what to do when it does not work.

The platform updates itself at night, in the same window as the apps ([Keep apps up to date](https://get.eigen-platform.com/docs/guide/updates.md)). **The platform itself** on Updates, `https://console.cell.example.com/updates`, says which version runs, when the next one comes and how the last ones went. Your servers' Ubuntu gets its security updates by itself too. There is nothing to do: a new version has run elsewhere for a while before your cell takes it, your apps keep running, and the console stays open. What somebody changes in the middle of it may wait a few seconds and then goes through by itself; the console says so. Now and then a version takes the console away for less than a minute. When the console, the sign-in or one of your apps does not come back, the version before returns by itself and nothing is lost.

## Put it off, or have it sooner

To keep it away from a bad week, or to have it sooner (admins only):

- **Not now** moves it past tonight, three windows or a week, with your reason beside it.
- **Hold this version** keeps the version until you press **Let it update by itself**. Hold it only for a short time: security fixes come this way too. After many months it may need two or three nights to catch up, one version after the other.
- **Update now** starts it within a few minutes, at any time of day.
- **What changes?** shows what the version brings.

Your assistant can do all of this for you: "keep the platform as it is until January".

## If it does not work

- **The platform itself** says that it stayed on its version: the new one did not start here and went back. Nothing is lost, and the next version comes as usual. **Try it again now** takes the same one once more.
- **The platform itself** says that the last update got stuck: going back failed too. The first machine tries again every hour; on it, `sudo journalctl -u cell-update` says why. A newer version may solve it: the cell takes one as soon as it is out, and **Update now** starts it at once.
- A warning says that the platform cannot update itself: its update did not even begin three nights in a row. The warning names the reason and what to do: free room on the first machine or give it a larger disk, let it reach github.com and ghcr.io, or switch its updates on again (`sudo systemctl enable --now cell-update.timer`). Everything runs on the version before meanwhile. When it says that the update did not finish, it hangs: the machine stops it after six hours and goes on from there by itself, and `sudo tail /var/log/cell-install.log` shows what it waits for.
- The power went out in the middle of a platform update: nothing to do. It goes on by itself when the machine is back, and if it does not work, the version before returns.

## Details

- The platform: `GET /v0/platform-update` has the version, the state, when the next one comes and the last updates; `PUT /v0/platform-update` takes `do` (`now`, `later` with `windows`, `hold`, `auto`) and a `reason`; `GET /v0/platform-update/notes` reads the release notes. Each cell takes a new version on one of the three nights after it is out, at most a week later, and never while a backup, a restore or a change runs. A version that closes a security hole comes the next night.
