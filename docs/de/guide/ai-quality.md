> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Antworten der KI ansehen und bewerten

Sieh jede Antwort der Agenten oder deiner eigenen KI Schritt für Schritt, bewerte sie und vergleiche Versionen, mit Langfuse auf deiner Plattform.

Langfuse zeigt, wie eine KI zu einer Antwort kam: jede Frage, was die KI nachgesehen hat, jeden Aufruf eines Modells mit seinen Kosten und was sie gesagt hat. Du bewertest Antworten, sammelst die aufschlussreichen und vergleichst eine neue Version mit der alten. Die Agenten der Plattform sind von Anfang an dabei.

Du brauchst es, wenn jemand in deiner Firma KI baut oder verbessert. Ob die Agenten helfen und was sie kosten, zeigt schon **Wie es lief** unter Agenten ([Die Agenten fragen](https://get.eigen-platform.com/docs/de/guide/agents.md)).

Bevor du anfängst: Du brauchst die Rolle Admin. Langfuse ist eine der größeren Apps und braucht etwa 2,5 GB Arbeitsspeicher. Die Plattform prüft den Platz, bevor sie etwas installiert, und sagt dir, wenn er nicht reicht.

## Installieren

1. Öffne den Katalog, `https://console.cloud.example.com/catalog`, wähle Langfuse und installiere es. Oder sag Ops „installiere Langfuse“.
2. Warte ein paar Minuten. Beim ersten Start richtet es seine Datenbanken ein.
3. Öffne `https://langfuse.cloud.example.com` und klicke auf **Sign in with your cell account**.

Ergebnis: Du bist drin, mit einem Projekt, „AI in this cell“. Nach ein paar Minuten enthält es die Antworten der Agenten aus den letzten 30 Tagen, und jede neue folgt ein bis zwei Minuten, nachdem sie fertig ist.

## Eine Antwort ansehen

1. Öffne „AI in this cell“ und dann „Tracing“.
2. Klicke auf eine Antwort. Links stehen ihre Schritte, rechts, was in jeden hineinging und was herauskam.
3. Bewerte sie, oder nimm sie in ein Dataset auf, um dieselbe Frage später noch einmal zu stellen.

## Sehen, was eine App ihre KI fragt

Das gilt für eine App der Firma, die die Modelle der Plattform nutzt, etwa Paperless. In der App ändert sich nichts.

1. Öffne unter Apps, `https://console.cloud.example.com/apps`, die App und klicke unter **So ist sie eingerichtet** auf **KI**.
2. Klicke unter **Was die KI gefragt wird** auf **Anzeigen**. Oder sag Ops „zeig mir in Langfuse, was Paperless seine KI fragt“.

Ergebnis: Jede Frage steht mit ihrer Antwort ein paar Sekunden später in „AI in this cell“, unter dem Namen der App, mit Modell, Tokens und Dauer. **Nicht mehr zeigen** beendet das. Was schon da ist, bleibt.

Wer Langfuse öffnen darf, kann danach lesen, was Personen der KI dieser App schreiben. Sag es ihnen vorher.

## Die Antworten einer anderen KI schicken

Du kannst Langfuse für jedes Programm nutzen, auch für eines, das nichts mit der Plattform zu tun hat: mit deinem eigenen Schlüssel bei OpenAI, Anthropic oder einem anderen Anbieter, auf deinem Laptop, auf einem anderen Server oder als App der Firma auf der Plattform.

1. Erstelle in Langfuse ein eigenes Projekt dafür, damit es von dem der Plattform getrennt bleibt.
2. Wähle in den Einstellungen des Projekts „API Keys“ und dann „Create new API keys“. Nimm unter Permissions „Application“: Dieser Schlüssel kann senden und liest keine Antworten.
3. Kopiere die drei Zeilen, die Langfuse zeigt, in die Einstellungen deines Programms: den geheimen Schlüssel, den öffentlichen und die Adresse `https://langfuse.cloud.example.com`.
4. Baue Langfuse in das Programm ein. Für Python und JavaScript gibt es Bibliotheken. Alles andere schickt OpenTelemetry an `https://langfuse.cloud.example.com/api/public/otel`.

Das Programm braucht dafür kein Konto auf der Plattform, der Schlüssel reicht. Eine KI, die du nur auf der Website ihres Herstellers nutzt, etwa im Chat-Abo, hat kein Programm, das senden könnte. Dafür braucht es einen API-Schlüssel oder ein Tool, das Traces schickt.

## Wenn es nicht klappt

- „AI in this cell“ bleibt leer: Die Agenten haben in den letzten 30 Tagen nichts beendet, oder Langfuse ist noch nicht bereit. Wie es ihm geht, steht auf seiner Seite in der Console. Was ihm fehlt, kommt an, sobald es läuft.
- Eine Aufgabe erscheint ohne ihren Text: Sie war privat. Langfuse bekommt ihre Zeiten und Kosten, aber nichts von dem, was gesagt wurde.
- Langfuse meldet, dass es ein Modell eines Anbieters nicht erreicht: Es erreicht nichts außerhalb der Plattform. Für Antworten, die ein Modell bewertet, erstelle einen Schlüssel ([Andere Programme die Modelle der Plattform nutzen lassen](https://get.eigen-platform.com/docs/de/guide/model-keys.md)) und trag ihn in Langfuse mit der Adresse `https://models.cloud.example.com/v1` ein.

- Die Antworten einer App kommen nicht an: Sie ruft einen Anbieter mit einem eigenen Schlüssel auf, nicht die Modelle der Plattform. Dann schickt die App sie selbst, siehe oben.
- Einige Antworten einer App fehlen: Langfuse war da gerade aus oder startete neu. Die Antworten der Agenten werden noch einmal geschickt, die einer App nicht.
- Die persönliche App von jemandem kann nichts an Langfuse schicken: Solche Apps erreichen keine andere App. Als App der Firma geht es.

## Details

- Wer Langfuse öffnen darf, liest, was Personen und Agenten einander schreiben, und ist dort Admin. Deshalb kommen nur die Admins der Plattform hinein, bis du es für mehr öffnest ([Festlegen, wer eine App öffnen darf](https://get.eigen-platform.com/docs/de/guide/access.md)).
- Was eine App an ihre Modelle schickt, wird am Modell-Gateway der Plattform gelesen, nur bei den Apps, für die du es eingeschaltet hast. Diktat, Stimme und die Zahlen für die Suche (Embeddings) sind nicht dabei. Assistenten und Agenten schalten es mit `updateApp` ein.
- Alles bleibt auf der Plattform: die Antworten, die Bewertungen und die Nutzungsberichte von Langfuse, die ausgeschaltet sind. Ein Bild in der Seitenleiste, ein Zähler für Sterne, kommt von img.shields.io in deinen Browser. Das Kreuz auf dieser Karte entfernt es.
- Einige Funktionen von Langfuse brauchen eine Lizenz des Herstellers und bleiben aus.
