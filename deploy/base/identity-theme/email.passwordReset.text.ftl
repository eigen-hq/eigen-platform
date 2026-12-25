<#ftl output_format="plainText">
${msg("cellNewPasswordAt", realmName)}

${link}

${msg("cellUsername")}: ${user.username}
${msg("cellSignInAt")}: ${(user.attributes["cell-home"])!("https://console." + realmName)}

${msg("cellLinkOnce", linkExpirationFormatter(linkExpiration))}

${msg("cellNotYou")}
