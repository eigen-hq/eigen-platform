// How a client outside the cell connects to a database (E-370, E-NEW):
// each engine and tool spells "encrypt, do not verify" its own way, as the
// database's certificate is its own, signed by nobody the tool knows.

export type Engine = "postgres" | "mariadb" | "mysql";
export type Tool = "fields" | "jdbc" | "link" | "cli";

type EngineInfo = { key: Engine; name: string; logo: string; when: string };
const POSTGRES: EngineInfo = { key: "postgres", name: "PostgreSQL", logo: "postgresql", when: "The default: most apps and BI tools speak it, and it can grow later." };

export const ENGINES: readonly EngineInfo[] = [
  POSTGRES,
  { key: "mariadb", name: "MariaDB", logo: "mariadb", when: "For an app made for MySQL that also runs on MariaDB, such as BookStack. Open source." },
  { key: "mysql", name: "MySQL", logo: "mysql", when: "When an app needs MySQL itself. Take MariaDB if the app runs on either." },
];

export const engineOf = (key?: string): EngineInfo => ENGINES.find((e) => e.key === key) ?? POSTGRES;

export const TOOLS: readonly (readonly [Tool, string])[] = [
  ["fields", "Power BI · Excel"],
  ["jdbc", "DBeaver · Metabase"],
  ["link", "Link for code"],
  ["cli", "Command line"],
];

/** The tool a client is likely for, by its name; else the fields. */
export function toolFor(client: string): Tool {
  const word = (w: string) => new RegExp(`(^|-)(${w})(-|$)`).test(client.toLowerCase());
  if (word("dbeaver|metabase|datagrip|jdbc|superset|grafana")) return "jdbc";
  if (word("cli|shell|terminal|psql")) return "cli";
  if (word("app|code|script|etl|sync|server|api|backend")) return "link";
  return "fields";
}

export type Login = { engine: Engine; host: string; port: number; database: string; user: string; password: string };

/** What a person enters or pastes in tool, with a line on encryption. */
export function connection(l: Login, tool: Tool): { fields?: [string, string][]; text?: string; note: string } {
  const at = `${l.host}:${l.port}`;
  const pg = l.engine === "postgres";
  switch (tool) {
    case "fields":
      return {
        fields: [
          ["Server", at],
          ["Database", l.database],
          ["User name", l.user],
          ["Password", l.password],
        ],
        note: `Pick the ${pg ? "PostgreSQL" : "MySQL"} database source${pg ? "" : " (MariaDB speaks MySQL)"}. Keep encryption on: the cell refuses the login without it. If the tool checks the certificate, turn that off; the database's certificate is its own.`,
      };
    case "jdbc": {
      const q = `user=${encodeURIComponent(l.user)}&password=${encodeURIComponent(l.password)}`;
      const url = pg
        ? `jdbc:postgresql://${at}/${l.database}?sslmode=require&${q}`
        : l.engine === "mariadb"
          ? `jdbc:mariadb://${at}/${l.database}?sslMode=trust&${q}`
          : `jdbc:mysql://${at}/${l.database}?sslMode=REQUIRED&${q}`;
      return { text: url, note: "Paste it as the connection URL; the login is in it. It encrypts without checking the certificate." };
    }
    case "link": {
      const who = `${encodeURIComponent(l.user)}:${encodeURIComponent(l.password)}`;
      return pg
        ? { text: `postgresql://${who}@${at}/${l.database}?sslmode=require`, note: "For code and tools that take a database URL, as DATABASE_URL." }
        : {
            text: `mysql://${who}@${at}/${l.database}?ssl-mode=REQUIRED`,
            note: "For code and tools that take a database URL. Libraries spell encryption differently: if yours refuses ssl-mode, look up how it requires TLS without checking the certificate.",
          };
    }
    case "cli":
      return pg
        ? { text: `psql "postgresql://${encodeURIComponent(l.user)}@${at}/${l.database}?sslmode=require"`, note: "It asks for the password." }
        : l.engine === "mariadb"
          ? { text: `mariadb -h ${l.host} -P ${l.port} -u ${l.user} -p --ssl ${l.database}`, note: "It asks for the password." }
          : { text: `mysql -h ${l.host} -P ${l.port} -u ${l.user} -p --ssl-mode=REQUIRED ${l.database}`, note: "It asks for the password." };
  }
}
