> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Die KI-Modelle auswählen

Wähle den KI-Anbieter für Agenten und Apps, sein übliches und sein schnelles Modell, und erfahre, was er zu sehen bekommt.

Die Agenten brauchen ein KI-Modell, bevor sie für dich arbeiten können. Du wählst den Anbieter dahinter: einen Dienst wie Anthropic oder ein offenes Modell, das die Plattform selbst betreibt. Bis es eines gibt, verbindest du es überall dort, wo du einen Agenten fragst: Schreib deine Frage, wähle direkt darunter, woher die Antworten kommen, und sie wird beantwortet, sobald die KI da ist. Dasselbe **KI verbinden** steht dort, wo eine Installation oder eine Seite eine braucht. Fragt jemand aus dem Team, wartet die Frage, und die Admins bekommen eine Mail. Apps, Backups und Updates laufen ohne KI weiter.

Kein Schlüssel, aber ein Assistent im Monatsabo? Dann kann er die Arbeit der Agenten machen ([Deinen Assistenten die Arbeit der Agenten machen lassen](https://get.eigen-platform.com/docs/de/guide/duty.md)).

Bevor du anfängst: Du brauchst die Rolle Admin und für einen Anbieter von außen einen Schlüssel von ihm.

## Einen Schlüssel bekommen

Ein Schlüssel ist ein langes Passwort, das ein Anbieter für ein Programm erstellt. Du erstellst ihn einmal in deinem Konto dort, und nur dann wird er gezeigt. Einer reicht: Die Plattform sieht nach, was er kann, und nutzt ihn zum Denken, für schnelle Arbeit, Bilder und Videos. Du bezahlst dem Anbieter, was deine Agenten und Apps verbrauchen, lade also zuerst Guthaben auf das Konto: Ohne lehnt er jede Frage ab.

- Anthropic: Melde dich unter `https://platform.claude.com/keys/api-keys` an, klicke auf „Create key“, gib ihm einen Namen, etwa den deiner Firma, und kopiere ihn. Guthaben gibt es unter Billing.
- OpenAI: Melde dich unter `https://platform.openai.com/api-keys` an und klicke auf „Create new secret key“.
- Mistral: Melde dich unter `https://console.mistral.ai/api-keys` an und klicke auf „Create new key“.
- OpenRouter: Melde dich unter `https://openrouter.ai/settings/keys` an und klicke auf „Create API Key“.

Die Ersteinrichtung zeigt dieselben Schritte, mit einem Knopf zu jeder Seite. Füge den Schlüssel dort ein und klicke auf **Verbinden**: Die Plattform wählt die Modelle selbst, eines zum Nachdenken und eines für schnelle Arbeit, und probiert den Schlüssel mit einer kurzen Frage an jedes aus. So weißt du sofort, ob die Agenten eine Antwort bekommen. **Höchstens im Monat** ist, was alles mit KI ausgeben darf, Agenten und Apps: 50 $, wenn du nichts anderes einträgst, leer heißt ohne Limit ([Budgets für KI festlegen](https://get.eigen-platform.com/docs/de/guide/budget.md)). Funktioniert der Schlüssel, nennt die Einrichtung das Limit noch einmal, auch wenn du die KI für später gelassen hast und von der letzten Seite mit **Jetzt erledigen** zurückkommst.

## Einen Anbieter hinzufügen

1. Öffne KI, `https://console.cloud.example.com/ai`, klicke unter **Modelle nach Aufgabe** auf **Ändern ›** und dann auf **Anbieter hinzufügen**. Hat eine neue Plattform noch kein Modell, klicke dort stattdessen auf **Anbieter verbinden**.
2. Klicke unter **Woher kommen die Antworten?** auf eines: Anthropic, **Anderer Anbieter** oder ein offenes Modell auf deiner Plattform (siehe [Offene Modelle auf der Plattform betreiben](https://get.eigen-platform.com/docs/de/guide/cell-models.md)).
3. Bei einem anderen Anbieter klicke auf OpenAI, Mistral oder OpenRouter. **Anderer** ist jeder Dienst mit der API von OpenAI, auch auf eigener Hardware oder eine App der Plattform, die Programme hereinlässt: Gib seine **Adresse** ein, etwa `https://ai.example.com/v1`.
4. Prüfe den **Namen**: Er füllt sich aus der Adresse, kurz und klein geschrieben, etwa `anthropic`. Damit beginnen die Namen seiner Modelle: `anthropic/claude-sonnet-5-6`.
5. Gib den **Schlüssel** ein. Anthropic braucht einen, ein Server auf eigener Hardware vielleicht nicht.
6. Klicke auf **Modelle ansehen**. Die Plattform zeigt zwei Modelle aus der Liste des Anbieters, mit Preisen: das übliche, bei dem **Denkt nach** steht, und ein schnelles für **Schnelle Arbeit**, das viel weniger kostet. Darunter steht, was der Schlüssel noch kann, etwa **Bilder** und **Videos**.
7. Klicke auf **Diese Modelle nehmen**, oder wähle zuerst andere. Die Plattform stellt beiden eine kurze Frage, bevor sie etwas speichert. Bei einem Anbieter mit Modellen vieler Hersteller, etwa einem Router, gibt es keinen Vorschlag: Wähle das übliche, dann folgt ein schnelles desselben Herstellers.

Ergebnis: Der Anbieter steht in der Liste, mit Logo und Platz in der Reihenfolge. Nach etwa einer Minute können die Agenten ihn nutzen, und wartende Aufgaben beginnen von selbst.

## Üblich und schnell

Jeder Anbieter kann zwei Modelle haben. Das übliche macht die Arbeit der Agenten: eine Ursache finden, etwas ändern, dir antworten. Das schnelle ist für alles, was wenig Nachdenken braucht, etwa einen Titel oder das Sortieren von Mails, für einen Bruchteil des Preises.

- Ein Anbieter ohne schnelles Modell zeigt das, das die Plattform vorschlägt, etwa `claude-haiku-5-5`: Klicke auf der Seite KI unter **Modelle nach Aufgabe** auf **Ändern ›** und dann auf **Verwenden**. Würde es Geld sparen, bietet die Seite KI es dir von selbst an. Ohne eines macht das übliche auch die schnelle Arbeit, es geht also nichts kaputt.
- Die Agenten bleiben beim üblichen, weil sie Ursachen suchen und Dinge ändern. Einer einzelnen Frage gibst du das schnelle im Fragefeld, einem Agenten auf seiner Seite unter Agenten ([Festlegen, was die Agenten dürfen](https://get.eigen-platform.com/docs/de/guide/crew.md)) und einer App unter **KI** auf ihrer Seite.
- Wer das schnelle Modell will, fragt nach `fast`, nicht nach dem Namen eines Modells. Wechselst du den Anbieter, bekommt jede App und jeder Agent ohne eine Änderung dessen schnelles Modell.

## Ein Modell je Aufgabe

Die Seite KI zeigt sechs Aufgaben: **Denken**, **Schnelle Arbeit**, **Bilder**, **Videos**, **Diktieren** und **Vorlesen**. Jede steht auf **Automatisch**: Deine Anbieter machen sie in ihrer Reihenfolge, soweit sie es können. Diktieren und Vorlesen bleiben auf deiner eigenen Plattform und kosten nichts. Lass es so, oder klicke auf eine Aufgabe und dann auf **Eigene Auswahl**:

- Ein Modell: Es macht diese Aufgabe allein.
- **Nacheinander**: Fällt eines aus, übernimmt das nächste.
- **Arbeit aufteilen**: Jedes bekommt den Anteil, den du einstellst, etwa 70 und 30, und springt für die anderen ein.

Bei einer Aufgabe, die keiner kann, steht **Anbieter verbinden**. Anthropic erstellt keine Bilder oder Videos, OpenAI erstellt Bilder, und OpenRouter hat mit einem Schlüssel Modelle vieler Hersteller, auch für Bilder und Videos.

Unter **Bilder** erstellt **Ausprobieren** eines, und sein Preis zählt zum Budget. Die Agenten und dein eigener Assistent erstellen Bilder und Videos, wenn du sie darum bittest. Nur du kannst sie öffnen, und nach einer Woche werden sie gelöscht. Apps erreichen dieselben Modelle ([Festlegen, welche Modelle eine App nutzt](https://get.eigen-platform.com/docs/de/guide/app-models.md)).

Ein anderes Modell für **Diktieren** oder **Vorlesen** lohnt sich, wenn auf deinen Servern kein Platz für das eigene ist oder du eine andere Stimme willst. Was Menschen sagen oder was vorgelesen wird, geht dann an diesen Anbieter, auch aus deinen Apps, und zählt zum Budget. **Deine eigene Plattform** springt ein, wenn der Anbieter ausfällt, solange sie in der Liste steht. Diktierte Wörter kommen dann, sobald du aufhörst, nicht schon beim Sprechen. Unter **Vorlesen** wählst du die **Stimme**, und mit **Ausprobieren** hörst du sie. Die Stimme ist von einer KI; manche Anbieter wollen, dass du das den Menschen sagst, die sie hören.

Ein Monatsabo von ChatGPT oder Claude ist kein Schlüssel: Beide erlauben ihre Abos nur in den eigenen Programmen. Dein eigener Assistent kann damit die Arbeit der Agenten machen ([Deinen Assistenten die Arbeit der Agenten machen lassen](https://get.eigen-platform.com/docs/de/guide/duty.md)).

## Was der Anbieter bekommt

Arbeitet ein Agent mit einem Anbieter außerhalb der Plattform, bekommt dieser:

- was in der Aufgabe steht, und die angehängten Dateien;
- was der Agent bei der Arbeit liest, etwa den Zustand einer App, einen Ausschnitt aus dem Log oder eine Notiz;
- was eine App mit KI ihm schickt;
- für ein Bild oder Video die Beschreibung und die Bilder, die als Vorlage dienen;
- Aufnahmen und vorgelesene Texte, nur wenn du für **Diktieren** oder **Vorlesen** einen Anbieter gewählt hast.

Sonst fügt die Plattform nichts hinzu. Passwörter und Schlüssel erreichen nie einen Anbieter: Agenten können sie nicht lesen. Soll alles auf der Plattform bleiben, wähle ein offenes Modell darauf. Die Seite KI zeigt beide Seiten unter **Was nie nach außen geht**.

## Gut zu wissen

- Mehrere Anbieter stehen in einer Reihenfolge, ein neuer kommt ans Ende. Der erste liefert das übliche und das schnelle Modell der Plattform. Mit den Pfeilen daneben verschiebst du einen. Fällt einer immer wieder aus, springt der nächste ein.
- **Ändern** öffnet einen Anbieter wieder. Lass den **Schlüssel** leer, um den gespeicherten zu behalten. **Entfernen** nimmt ihn heraus, dann kommt der nächste dran.
- Schlüssel bleiben auf der Plattform: Die Console zeigt nie wieder einen, und Agenten sehen nie einen. Nur Admins sehen und ändern Modelle.
- Um die Kosten der KI zu begrenzen, siehe [Budgets für KI festlegen](https://get.eigen-platform.com/docs/de/guide/budget.md).

Tipp: Du kannst die Agenten bitten, etwa „Nimm Anthropic für die Agenten“. Der Agent schlägt die Änderung vor, du gibst dort den Schlüssel selbst ein und klickst auf **Ja, mach das**.

## Wenn es nicht klappt

- Bei Aufgaben steht **Wartet auf einen Agenten**: Noch funktioniert kein Anbieter, der Wechsel nach dem Speichern läuft noch (warte eine Minute), ein offenes Modell lädt noch, der Agent ist pausiert (siehe [Die Agenten fragen](https://get.eigen-platform.com/docs/de/guide/agents.md)), oder sein Budget ist erreicht (siehe [Budgets für KI festlegen](https://get.eigen-platform.com/docs/de/guide/budget.md)).
- Ein neuer Schlüssel wird abgelehnt: Die Meldung sagt, woran es liegt, und führt zur Seite in deinem Konto beim Anbieter. Gespeichert ist nichts. Die Namen hier sind die von OpenAI, bei einem anderen Anbieter steht seiner da.
  - „OpenAI nimmt diesen Schlüssel nicht an“: Oft fehlt am Anfang oder Ende etwas, oder er wurde dort gelöscht. Erstelle einen neuen, oder kopiere deinen noch einmal.
  - „Dein Konto bei OpenAI hat kein Guthaben“: Der Schlüssel stimmt, aber ohne Guthaben antwortet dort niemand, auch nicht, wenn ein dort gesetztes Limit erreicht ist. Lade welches auf, warte ein paar Minuten und versuche es noch einmal.
  - „Dieser Schlüssel darf zu wenig“: Er hat weniger Rechte, als die Agenten brauchen. Erstelle einen mit allen.
  - „OpenAI antwortet nicht mit“ und ein Modell: Dein Konto dort darf dieses Modell nicht nutzen, oder es gibt es nicht mehr. Wähle ein anderes.
  - OpenAI antwortet gerade nicht oder hat gerade zu viel zu tun: Das Problem liegt dort und nicht an deinem Schlüssel. Versuche es in ein paar Minuten noch einmal.
  - „Unter dieser Adresse ist keine KI“: Vergleiche die eingegebene Adresse mit der, die der Anbieter nennt. Bei den meisten endet sie auf `/v1`.
- „Der KI-Anbieter ... weist die Plattform ab“ auf der Seite Start und in einer Mail: Ein Anbieter, der funktioniert hat, nimmt den Schlüssel nicht mehr an, dein Guthaben dort ist aufgebraucht, oder das Modell gibt es nicht mehr. Der Text sagt, was davon, und die Seite KI führt zu dem, was hilft: ein neuer Schlüssel, Guthaben in deinem Konto dort oder ein anderes Modell. Die Arbeit der Agenten wartet, oder der nächste Anbieter antwortet. Ist es gelöst, geht es von selbst weiter.
- Ein Anbieter lässt sich nicht ändern oder entfernen, und die Meldung nennt Agenten: Sie nutzen eines seiner Modelle. Gib ihnen zuerst ein anderes.
- Die Anbieter haben sich inzwischen geändert: Jemand anderes hat gleichzeitig gespeichert. Öffne den Anbieter neu, gib den Schlüssel noch einmal ein und speichere.
- Eine Aufgabe scheitert sofort, nachdem ein Anbieter entfernt wurde: Sie lief mit einem seiner Modelle. Frag noch einmal mit einem anderen.

## Details

- **Name**: Buchstaben, Ziffern und Bindestriche, höchstens 24 Zeichen, nicht `default` oder `fast` und nicht mit `cell` am Anfang.
- Die Vorschläge kommen aus der Liste des Anbieters, die die Plattform einmal am Tag neu liest, und der Preisliste des Release: das neueste Modell in der Preisklasse eines üblichen, das Tools nutzen kann, und das neueste desselben Herstellers für höchstens ein Viertel davon.
- Die Prüfung eines neuen Schlüssels: Die Plattform stellt beiden Modellen eine kurze Frage und lässt sie mit einem einzigen Token antworten, höchstens 30 Sekunden lang. Das kostet einen winzigen Teil eines Cents. Die Liste der Modelle allein beweist nichts: Sie kommt auch bei einem Konto ohne Guthaben. Sagt ein Anbieter „too many requests“, hat er den Schlüssel angenommen, also wird er gespeichert. Ein eigener Server, der sein Modell noch lädt, wird gespeichert, sobald er seine Liste zeigt. Scheitert die Prüfung, wird nichts gespeichert.
- Nach dem Speichern startet das Modell-Gateway innerhalb von etwa einer Minute neu. Agenten warten darauf, Aufrufe einer App können beim alten Anbieter landen oder scheitern, bis das Modell läuft.
- Ein Anbieter mit einer anderen Art oder Adresse braucht seinen Schlüssel neu, damit ein Schlüssel nie dorthin geht, wo du ihn nicht eingegeben hast.
- Einspringen: Bei zwei oder mehr Anbietern pausiert einer, der zweimal nacheinander scheitert (ein Serverfehler, „too many requests“, ein abgelehnter Schlüssel, kein Guthaben, keine Verbindung oder neun Minuten ohne ein Wort), eine Minute lang, und der nächste antwortet. Ein einzelner pausiert nie. Vorher gescheiterte Aufrufe erreichen, wer gefragt hat: Agenten versuchen es ein paar Minuten lang wieder, dann warten ihre Aufgaben und gehen von selbst weiter, sobald ein Anbieter antwortet, spätestens eine Stunde danach. Eine App sieht den Fehler. Speicherst du einen Anbieter, versuchen es alle wartenden Aufgaben sofort.
- **Wie die Modelle gefragt werden**, unter den Anbietern: **Tokens pro Stunde** begrenzt jeden Agenten und jede App für sich (leer: ohne Limit). Darüber hinaus heißt es „too many requests“, bis die Stunde um ist, und ein Agent wartet darauf. **Modell für lange Gespräche** (`provider/model`, mit **Tokens, die es fasst**, seinem Kontextfenster) übernimmt ein Gespräch ab etwa 100.000 Tokens. Ohne eines fasst der Agent das Gespräch für sich zusammen und macht weiter.
- Wer auf **Automatisch** Bilder oder Videos erstellt: der erste Anbieter, der ein Modell dafür hat, mit dem besten seiner Liste, das das Release kennt. Fällt es aus, pausiert es eine Minute, und das nächste versucht es. Lehnt ein Anbieter eine Bitte wegen ihres Inhalts ab, geht sie an keinen anderen. Höchstens vier entstehen gleichzeitig je Mensch, App oder Schlüssel.
- Namen der Modelle: `default` macht das Denken, `fast` die schnelle Arbeit, auf **Automatisch** mit dem üblichen und dem schnellen Modell des ersten Anbieters; `provider/model` das eines beliebigen Anbieters, `cell-` und ein Name eines, das die Plattform selbst betreibt. Das eigene Modell eines Agenten legt ein Admin auf dessen Seite unter Agenten fest. Im Fragefeld steht eine Auswahl, sobald es mehr als ein Modell gibt.
- Das Bild auf der Seite KI zeigt das Geld dieses Monats, von denen, die gefragt haben, zu den Modellen, die geantwortet haben. **Alle anzeigen ›** unter **Wer die KI nutzt** öffnet **Wer die Modelle nutzt**: jeden Agenten, jede App und jeden Schlüssel für außen mit den Tokens der letzten 30 Tage und, aufgeklappt, mit Modellen und Aufrufen, seit das Gateway zuletzt startete. Jede Änderung an einem Anbieter beginnt diese Zählung neu. Welches Modell bei jedem Namen einer App antwortet: siehe [Festlegen, welche Modelle eine App nutzt](https://get.eigen-platform.com/docs/de/guide/app-models.md).
- Agenten lesen die Einstellung (`getModels`, `listCellModels`, `getModelRoom`) und schlagen `setModels` oder `setCellModel` vor, von selbst gilt so ein Vorschlag nie. Die Modelle einer Aufgabe legen sie mit `setModelJob` fest, Bilder und Videos erstellen sie mit `makeMedia`. Die Reihenfolge ändern, einen Anbieter entfernen, das Token-Limit setzen, Schlüssel erstellen oder Budgets festlegen können sie nicht.
