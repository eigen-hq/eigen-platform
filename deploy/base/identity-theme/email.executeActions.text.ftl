<#ftl output_format="plainText">
<#assign first = ((user.attributes["cell-first"])!"") == "true">
<#if first>
Your cell is ready. Your company's own place for its apps, people and data runs at ${realmName}. You are its first admin: open the link below to set your password, then sign in and look around.
<#else>
You have an account at ${realmName}. Open the link below to set your password, then sign in.
</#if>

${link}

Username: ${user.username}
Sign in at: https://console.${realmName}

<#if first>At the first sign-in you also set up a second factor<#else>The first sign-in may also ask for a second factor</#if>: have an authenticator app ready on your phone.

The link is valid for ${linkExpirationFormatter(linkExpiration)} and signs in as you: do not pass it on. If you did not expect this mail, ignore it.
