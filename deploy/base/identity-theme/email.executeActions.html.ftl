<#-- The invite (E-79): the person sets a password, then signs in. The
     cell's first person (E-474) learns from it that the cell is ready. -->
<#assign first = ((user.attributes["cell-first"])!"") == "true">
<#assign console = "https://console." + realmName>
<html lang="en">
<body style="margin:0;padding:32px 16px;background:#f4f0e9;font:15px/1.5 system-ui,sans-serif;color:#2b2f45">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0"><tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:480px;background:#ffffff;border:1px solid #e4dccf;border-radius:20px">
<tr><td style="padding:28px">
<p style="margin:0 0 20px;color:#6b6658;font-weight:500">${realmName}</p>
<h1 style="margin:0 0 12px;font-size:26px;line-height:1.15;font-weight:500;letter-spacing:-0.02em"><#if first>Your cell is ready<#else>You have an account</#if></h1>
<p style="margin:0 0 20px;color:#6b6658"><#if first>Your company's own place for its apps, people and data runs at ${realmName}. You are its first admin: set your password, then sign in and look around.<#else>You can sign in at ${realmName} from now on. Set your password first.</#if></p>
<p style="margin:0 0 24px"><a href="${link}" style="display:inline-block;padding:10px 18px;border-radius:12px;background:#2b2f45;color:#ffffff;font-weight:500;text-decoration:none">Set your password</a></p>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin:0 0 20px;border-top:1px solid #e4dccf;border-bottom:1px solid #e4dccf">
<tr><td style="padding:12px 16px 4px 0;color:#8a8578;white-space:nowrap">Username</td><td width="100%" style="padding:12px 0 4px"><strong>${user.username}</strong></td></tr>
<tr><td style="padding:4px 16px 12px 0;color:#8a8578;white-space:nowrap">Sign in at</td><td style="padding:4px 0 12px"><a href="${console}" style="color:#2b2f45">${console}</a></td></tr>
</table>
<p style="margin:0 0 12px;color:#6b6658;font-size:13px"><#if first>At the first sign-in you also set up a second factor<#else>The first sign-in may also ask for a second factor</#if>: have an authenticator app ready on your phone.</p>
<p style="margin:0;color:#8a8578;font-size:13px">The link is valid for ${linkExpirationFormatter(linkExpiration)} and signs in as you: do not pass it on. If you did not expect this mail, ignore it.</p>
</td></tr>
</table>
</td></tr></table>
</body>
</html>
