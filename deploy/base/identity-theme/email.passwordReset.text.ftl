<#ftl output_format="plainText">
Someone asked for a new password for your account at ${realmName}. If it was you, open the link below and choose one, then sign in with it.

${link}

Username: ${user.username}
Sign in at: ${(user.attributes["cell-home"])!("https://console." + realmName)}

The link works once and is valid for ${linkExpirationFormatter(linkExpiration)}. Do not pass it on.

It was not you? Then do nothing: your password stays as it is. If it happens again, tell an admin of your company.
