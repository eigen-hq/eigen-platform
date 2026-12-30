> Index of all pages: https://get.eigen-platform.com/docs/llms.txt

# Work from the terminal

The command eigen does in a terminal what the console does: apps, backups, people, machines, your own code. Scripts and AI agents use it too.

The command `eigen` runs on a Mac and on Linux. It has your account and your rights, nothing more.

## Set it up

1. Install it, for yourself alone:
   ```
   curl -fsSL https://api.cell.example.com/v0/cli/install.sh | sh
   ```
2. Sign in. Your browser opens and asks for your password and your second factor:
   ```
   eigen login cell.example.com
   ```
3. See whether it works:
   ```
   eigen status
   ```

Result: the state of your apps and machines, and what waits for you.

## Every day

```
eigen apps list                      your apps
eigen apps install                   pick one from the catalog
eigen apps logs nextcloud -f         watch a log
eigen backups restore nextcloud      bring data back
eigen people invite anna@cell.example.com
eigen deploy                         run the folder you are in as an app
eigen inbox                          answer what waits for you
eigen ask "Why is Nextcloud slow?"   have the agents look
```

Leave a name out and it lets you pick. `--help` after any command shows what it takes.

## In scripts and for AI agents

- `--json` gives one JSON document and never asks. With `error` in it, something went wrong. Only `eigen apps logs` gives a document for each line.
- `--fields name,url` keeps some fields, `--jq` filters.
- It ends with 0 when done, 1 when it failed, 2 when something is missing or wrong in the call, 3 when somebody has to sign in, 4 when it waits for a person's yes.
- What is hard to take back needs `--yes`, and the exact name: an account name or a mail address, not "Anna".
- `eigen apps remove` deletes data for good only with `--delete-data`. Somebody's own app always goes with its data, so there a script needs both.
- An approval names what was looked at: take `revision` from `eigen changes view <change> --json` and give it to `eigen changes approve` as `--revision`. If the app changed in between, nothing happens.
- `eigen --help --json` describes every command at once. `eigen api` calls any operation of the platform.
- A script signs in as an account of its own. Give it `EIGEN_COMPANY`, `EIGEN_ACCOUNT` and `EIGEN_PASSWORD`, which is that account's app password.

## If it does not work

- It is not found after installing: the installer names a line for your shell's settings. Add it and open a new terminal.
- The computer has no browser: `eigen login --no-browser` shows an address. Open it anywhere, sign in and copy the code back. Give this code to nobody.
- It asks you to sign in again: a sign-in ends like one in the browser. Some changes, such as making somebody an admin, want a fresh one.

## Details

The sign-in stays in your computer's keychain. Without one, as on many servers, it lies in a file only you can read. `eigen logout` ends it, and so does signing out everywhere in the console. `eigen update` brings the command to the version of your platform. For another company, `eigen login` there too, then `eigen switch`.
