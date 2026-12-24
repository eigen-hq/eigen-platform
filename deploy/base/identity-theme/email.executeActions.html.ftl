<#-- The invite (E-79): the person sets a password, then signs in. The
     cell's first person (E-474) learns from it that the cell is ready. -->
<#assign first = ((user.attributes["cell-first"])!"") == "true">
<#assign inviter = (user.attributes["cell-inviter"])!"">
<#assign company = (user.attributes["cell-inviter-company"])!"">
<#-- Someone from outside (E-939) is told which apps they are let in to. -->
<#assign opens = (user.attributes["cell-inviter-opens"])!"">
<#assign until = (user.attributes["cell-inviter-until"])!"">
<#-- Where they begin (E-981): the start page, or the console. -->
<#assign home = (user.attributes["cell-home"])!("https://console." + realmName)>
<html lang="en">
<body style="margin:0;padding:32px 16px;background:#f1f2f5;font:15px/1.5 'Plus Jakarta Sans',system-ui,sans-serif;color:#121317">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0"><tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:480px;background:#ffffff;border-radius:20px">
<tr><td style="padding:28px">
<p style="margin:0 0 20px;color:#5c5e63;font-weight:500"><#if company?has_content>${company}<#else>${realmName}</#if></p>
<h1 style="margin:0 0 12px;font-size:26px;line-height:1.15;font-weight:700;letter-spacing:-0.03em"><#if first>Your cell is ready<#elseif inviter?has_content>${inviter} invited you<#else>You have an account</#if></h1>
<p style="margin:0 0 20px;color:#5c5e63"><#if first>Your company's own place for its apps, people and data runs at ${realmName}. You are its first admin: set your password, then sign in and look around.<#elseif opens?has_content>Your account opens ${opens}<#if company?has_content> at ${company}</#if><#if until?has_content>, until ${until}</#if>. Choose your password, then sign in with it.<#else>One account opens the apps <#if company?has_content>of ${company}<#else>at ${realmName}</#if>. Choose your password, then sign in with it.</#if></p>
<p style="margin:0 0 24px"><a href="${link}" style="display:inline-block;padding:12px 22px;border-radius:999px;background:#121317;color:#ffffff;font-weight:600;text-decoration:none">Set your password</a></p>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin:0 0 20px;border-top:1px solid #e3e4e8;border-bottom:1px solid #e3e4e8">
<tr><td style="padding:12px 16px 4px 0;color:#5c5e63;white-space:nowrap">Username</td><td width="100%" style="padding:12px 0 4px"><strong>${user.username}</strong></td></tr>
<tr><td style="padding:4px 16px 12px 0;color:#5c5e63;white-space:nowrap">Sign in at</td><td style="padding:4px 0 12px"><a href="${home}" style="color:#121317">${home}</a></td></tr>
</table>
<p style="margin:0 0 12px;color:#5c5e63;font-size:13px"><#if first>At the first sign-in you also set up a second factor<#else>The first sign-in may also ask you to connect your phone</#if>: for that, have an authenticator app ready on it, such as Microsoft or Google Authenticator. Both are free in the phone's app store.</p>
<p style="margin:0;color:#5c5e63;font-size:13px">The link is valid for ${linkExpirationFormatter(linkExpiration)} and signs in as you: do not pass it on. If you did not expect this mail, ignore it.</p>
</td></tr>
</table>
</td></tr></table>
</body>
</html>
