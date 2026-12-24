<#ftl output_format="plainText">
<#assign first = ((user.attributes["cell-first"])!"") == "true">
<#assign inviter = (user.attributes["cell-inviter"])!"">
<#assign company = (user.attributes["cell-inviter-company"])!"">
<#assign opens = (user.attributes["cell-inviter-opens"])!"">
<#assign until = (user.attributes["cell-inviter-until"])!"">
<#if first>
Your cell is ready. Your company's own place for its apps, people and data runs at ${realmName}. You are its first admin: open the link below to set your password, then sign in and look around.
<#else>
<#if inviter?has_content>${inviter} invited you.<#else>You have an account.</#if> <#if opens?has_content>It opens ${opens}<#if company?has_content> at ${company}</#if><#if until?has_content>, until ${until}</#if>.<#else>It opens the apps <#if company?has_content>of ${company}<#else>at ${realmName}</#if>.</#if> Open the link below to choose your password, then sign in with it.
</#if>

${link}

Username: ${user.username}
Sign in at: ${(user.attributes["cell-home"])!("https://console." + realmName)}

<#if first>At the first sign-in you also set up a second factor<#else>The first sign-in may also ask you to connect your phone</#if>: for that, have an authenticator app ready on it, such as Microsoft or Google Authenticator. Both are free in the phone's app store.

The link is valid for ${linkExpirationFormatter(linkExpiration)} and signs in as you: do not pass it on. If you did not expect this mail, ignore it.
