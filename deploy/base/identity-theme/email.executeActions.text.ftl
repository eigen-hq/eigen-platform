<#ftl output_format="plainText">
<#include "../invite.ftl">
${title}. ${says}

${link}

${msg("cellUsername")}: ${user.username}
${msg("cellSignInAt")}: ${(user.attributes["cell-home"])!("https://console." + realmName)}

${msg(first?then("cellFactor", "cellFactorMaybe"))}

${msg("cellLinkIsYou", linkExpirationFormatter(linkExpiration))}
