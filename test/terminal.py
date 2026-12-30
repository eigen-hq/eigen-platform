"""Runs a command in a terminal as a person sits at one, for test/first.sh.

  terminal.py <recording> <user> <command> [<wait for> <type>]...

Types each answer once its text has shown up since the one before. Prints the
screen as it stands at the end, with what scrolled away above it, and keeps the
recording (asciinema plays it). Ends with the command's code; 124 if a text
never came.
"""
import codecs, fcntl, json, os, pty, re, select, struct, sys, termios, time

COLS, ROWS, MINUTES = 80, 40, 20
ASKED = 3  # minutes until a question that is waited for has to be there


def play(text):
    """The lines a terminal shows after text: what is written over is gone."""
    lines, row, at = [""], 0, 0
    text = re.sub(r"\x1b\][^\x07\x1b]*(\x07|\x1b\\)", "", text)  # titles and links
    for part in re.findall(r"\x1b\[[0-9;?]*[A-Za-z]|\r|\n|[^\x1b\r\n]+|\x1b", text):
        up = re.fullmatch(r"\x1b\[([0-9]*)A", part)
        if part == "\n":
            row, at = row + 1, 0
            if row == len(lines):
                lines.append("")
        elif part == "\r":
            at = 0
        elif up:
            row = max(0, row - int(up[1] or 1))
        elif part in ("\x1b[K", "\x1b[J"):
            lines[row] = lines[row][:at]
            if part == "\x1b[J":
                del lines[row + 1:]
        elif not part.startswith("\x1b"):
            line = lines[row].ljust(at)
            lines[row] = line[:at] + part + line[at + len(part):]
            at += len(part)
    return "\n".join(line.rstrip() for line in lines)


def main():
    recording, user, command, *answers = sys.argv[1:]
    answers = list(zip(answers[::2], answers[1::2]))
    pid, terminal = pty.fork()
    if pid == 0:
        os.environ["TERM"] = "xterm-256color"
        # "-" stands for whoever runs this.
        if user == "-":
            os.execvp("bash", ["bash", "-c", command])
        os.execvp("runuser", ["runuser", "-u", user, "--", "bash", "-c", "cd && " + command])
    fcntl.ioctl(terminal, termios.TIOCSWINSZ, struct.pack("HHHH", ROWS, COLS, 0, 0))
    start, decode, everything, new = time.time(), codecs.getincrementaldecoder("utf-8")("replace").decode, "", ""
    typed = start
    with open(recording, "w", buffering=1) as f:
        f.write(json.dumps({"version": 2, "width": COLS, "height": ROWS}) + "\n")
        while True:
            now = time.time()
            if now - start > MINUTES * 60 or answers and now - typed > ASKED * 60:
                print(play(everything))
                sys.exit(124)
            if not select.select([terminal], [], [], 5)[0]:
                continue
            try:
                out = os.read(terminal, 4096)
            except OSError:  # the terminal closes with the command
                break
            if not out:
                break
            text = decode(out)
            f.write(json.dumps([round(time.time() - start, 3), "o", text]) + "\n")
            everything += text
            new += text
            if answers and answers[0][0] in new:
                time.sleep(1)
                os.write(terminal, answers.pop(0)[1].encode())
                new, typed = "", time.time()
    code = os.waitstatus_to_exitcode(os.waitpid(pid, 0)[1])
    print(play(everything))
    sys.exit(124 if answers else code % 256)


if __name__ == "__main__":
    main()
