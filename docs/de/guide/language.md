> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Deine Sprache wählen

Console, Anmeldeseite, Mails und Agenten sprechen Deutsch oder Englisch, mit jeder Person in ihrer Sprache.

Die Console, diese Anleitung, die Anmeldeseite, jede Mail, die Agenten und dein Assistent auf der Plattform sprechen Deutsch oder Englisch, mit jeder Person in ihrer Sprache. Einstellen musst du nichts: Beim ersten Besuch übernimmt die Plattform die Sprache des Browsers und merkt sie sich am Konto.

## Eine andere wählen

1. Öffne die Einstellungen, `https://console.cloud.example.com/me`.
2. Klicke unter **Wie ich mit dir rede** auf **English** oder **Deutsch**.

Ergebnis: Die Console wechselt in diese Sprache, die nächsten Antworten der Agenten auch. Die Anmeldeseite, deine Mails und alle Apps, die nach deiner Sprache fragen, folgen.

Auf der Anmeldeseite steht die andere Sprache ganz unten. Ein Klick darauf ändert die Seite, und mit deiner nächsten Anmeldung auch dein Konto. Wer die Anmeldeseite auf Deutsch liest, will auch den Rest auf Deutsch.

Oder sag es einem Agenten oder deinem eigenen Assistenten: „Sprich ab jetzt Deutsch mit mir.“

## Die Sprache der Firma

Wer neu ist, hat hier noch keine Sprache. Die Einladung kommt in der Sprache der Firma. Das ist die des ersten Admins, bis sie jemand ändert:

1. Öffne **Team und Zugriff**, `https://console.cloud.example.com/team`.
2. Klicke auf **Deine Firma** und dann auf **English** oder **Deutsch**.

Ergebnis: Die nächste Einladung kommt in dieser Sprache. Apps, die nach der Sprache der Firma fragen, zum Beispiel Eigen CRM, starten damit.

## Gut zu wissen

- Namen, Nachrichten, Titel und alles, was Personen geschrieben haben, bleiben, wie sie sind. Davon wird nichts übersetzt.
- Eine Warnung bekommt jeder Admin in der eigenen Sprache, ein Kanal in der Sprache der Firma.
- Das Notfallblatt und die Zusammenfassung der Nachweise kommen in der Sprache der Firma.

## Details

- `getMyPreferences` und `setMyPreferences` tragen die Sprache einer Person (`language`: `en` oder `de`), `getCompany` und `setCompany` die der Firma. Fehlt sie in einer Änderung, bleibt sie.
- Eine App erfährt die Sprache einer Person bei der Anmeldung aus dem Claim `locale` (OpenID Connect) und über die Konten, die die Plattform in ihr pflegt (SCIM-Attribut preferredLanguage). Die der Firma bekommt sie als Wert ihrer Einstellungen, über den Platzhalter `.cell.language` in ihrem Manifest.
- `CELL_LANGUAGE=de` legt beim Installieren die Sprache der Firma fest. Dann ist schon die Mail an den ersten Admin auf Deutsch.
