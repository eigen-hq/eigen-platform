> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Deinen Assistenten die Arbeit der Agenten machen lassen

Das KI-Abo, das du schon hast, reicht: Dein Assistent kommt regelmäßig vorbei und erledigt, was für die Agenten der Plattform wartet.

Die Agenten brauchen eine KI zum Nachdenken. Bezahlst du monatlich für einen Assistenten wie Claude, kann der ihre Arbeit machen: Er kommt jede Stunde oder jeden Morgen vorbei, nimmt sich, was wartet, findet die Ursache, repariert, was sich rückgängig machen lässt, und sagt dir, wofür er dich braucht. Du brauchst keinen Schlüssel und zahlst nichts extra.

Bevor du anfängst: Du brauchst die Rolle Admin und einen Assistenten, der eine Aufgabe von selbst wiederholen und dabei seine Konnektoren nutzen kann.

## Einrichten

1. Öffne KI, `https://console.cloud.example.com/ai`, und klicke auf **Meinen Assistenten nutzen**. Die Ersteinrichtung bietet dasselbe als **Dein eigener Assistent** an.
2. Verbinde deinen Assistenten mit der Plattform, falls er es noch nicht ist ([Deinen eigenen Assistenten verbinden](https://get.eigen-platform.com/docs/de/guide/assistant.md)).
3. Kopiere den Text unter **Gib ihm das als wiederkehrende Aufgabe** und lege damit in deinem Assistenten eine geplante Aufgabe an. Am besten kommt er jede Stunde, jeden Morgen reicht aber auch.
4. Erlaube ihm, die Tools der Plattform zu nutzen, ohne dich jedes Mal zu fragen. Sonst wartet er bei jedem Schritt auf dich.

In Claude, im Web oder in der Desktop-App (alle bezahlten Abos). Die Wörter hier sind die der englischen Oberfläche:

1. Wähle in der Seitenleiste „Scheduled“ oder öffne `https://claude.ai/scheduled-task`, dann „New task“ und „Set up manually“.
2. Gib ihr einen Namen, füge den Text ein, wähle „Auto“ als Freigabemodus und wie oft sie läuft. Lass den Ordner leer, damit sie auch läuft, wenn dein Computer aus ist.
3. Steht ein Tool der Plattform in deinen Konnektoren auf „Always ask“, erlaube es dort.

Bei einem Enterprise-Abo schaltet zuerst ein Owner die geplanten Aufgaben ein.

Ergebnis: Die Seite sagt, wie oft dein Assistent vorbeikommt, wann er zuletzt da war und wie viel er erledigt hat. Willst du ihn sofort arbeiten sehen, sag ihm in einem Chat: „Kümmere dich um unsere IT.“

## Was du erwarten kannst

- Er arbeitet nach den Regeln deiner Agenten: dieselben Tools, dieselben Rechte, alles aufgezeichnet. Was die Genehmigung einer Person braucht, wartet wie immer auf dich.
- Er bekommt, was der Plattform aufgefallen ist, was du selbst gefragt hast, und Anfragen nach Software. Was andere aus dem Team einen Agenten fragen, geht nie an ihn.
- Für Antworten in der Console, für dich und für alle, braucht die Plattform eine eigene KI ([Die KI-Modelle auswählen](https://get.eigen-platform.com/docs/de/guide/models.md)). Hat sie eine, arbeiten die Agenten damit, und dein Assistent nimmt nur, was sie übrig lassen.
- Was er bei der Arbeit liest, geht an seinen Anbieter, wie in deinen anderen Chats mit ihm.
- Ein Besuch verbraucht etwas von deinem Abo. Ist nichts zu tun, ist er kurz.

## Wenn es nicht klappt

- Er bleibt weg: Nach drei Tagen, oder nach dem Doppelten seiner üblichen Pause, wenn das länger ist, bekommst du eine Mail, und die Seite KI sagt es. Sieh nach, ob seine Aufgabe noch läuft und ob er noch verbunden ist. Bis dahin laufen Updates, Backups und Prüfungen weiter, und Warnungen erreichen dich, ohne dass ein Agent vorher nachgesehen hat.
- Er fragt dich bei jedem Schritt: Der Freigabemodus seiner Aufgabe oder der Tools der Plattform steht auf Nachfragen.
- Er sagt, dass nichts wartet: Dann ist alles erledigt. Um das meiste kümmert sich die Plattform ganz ohne KI.
- Du willst aufhören: Beende die Aufgabe in deinem Assistenten und klicke dann auf der Seite KI auf **Nicht mehr auf ihn warten**.

## Details

- `takeWork` übergibt die nächste Arbeit mit den Anweisungen des Agenten, `doWork` macht mit dessen Tools jeweils einen Schritt, bis sie fertig ist. `getDuty` sagt, wer vorbeikommt und was wartet, `endDuty` vergisst es.
- Immer nur ein Assistent hat Dienst: der, der zuletzt da war. Das Aktivitätsprotokoll nennt den Agenten und wessen Assistent für ihn gearbeitet hat.
- Arbeit, die er 45 Minuten lang halb fertig liegen lässt, geht an den nächsten Besuch, der liest, was bis dahin getan wurde.
- Hat jemand Dienst, wartet eine Warnung auf den nächsten Besuch, höchstens einen Tag, bevor sie als Mail rausgeht. Sind Daten in Gefahr, wartet sie wie immer eine Stunde.
