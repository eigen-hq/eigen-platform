<#-- A forgotten password (E-933): the link to a new one, in the look of the
     invite (email.executeActions.html.ftl). -->
<#-- Where they begin (E-981): the start page, or the console. -->
<#assign home = (user.attributes["cell-home"])!("https://console." + realmName)>
<html lang="en">
<body style="margin:0;padding:32px 16px;background:#f1f2f5;font:15px/1.5 'Plus Jakarta Sans',system-ui,sans-serif;color:#121317">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0"><tr><td align="center">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:480px;background:#ffffff;border-radius:20px">
<tr><td style="padding:28px">
<p style="margin:0 0 20px;color:#5c5e63;font-weight:500">${realmName}</p>
<h1 style="margin:0 0 12px;font-size:26px;line-height:1.15;font-weight:700;letter-spacing:-0.03em">A new password</h1>
<p style="margin:0 0 20px;color:#5c5e63">Someone asked for one for your account. If it was you, choose it here, then sign in with it.</p>
<p style="margin:0 0 24px"><a href="${link}" style="display:inline-block;padding:12px 22px;border-radius:999px;background:#121317;color:#ffffff;font-weight:600;text-decoration:none">Choose a new password</a></p>
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="margin:0 0 20px;border-top:1px solid #e3e4e8;border-bottom:1px solid #e3e4e8">
<tr><td style="padding:12px 16px 4px 0;color:#5c5e63;white-space:nowrap">Username</td><td width="100%" style="padding:12px 0 4px"><strong>${user.username}</strong></td></tr>
<tr><td style="padding:4px 16px 12px 0;color:#5c5e63;white-space:nowrap">Sign in at</td><td style="padding:4px 0 12px"><a href="${home}" style="color:#121317">${home}</a></td></tr>
</table>
<p style="margin:0 0 12px;color:#5c5e63;font-size:13px">The link works once and is valid for ${linkExpirationFormatter(linkExpiration)}. Do not pass it on.</p>
<p style="margin:0;color:#5c5e63;font-size:13px">It was not you? Then do nothing: your password stays as it is. If it happens again, tell an admin of your company.</p>
</td></tr>
</table>
</td></tr></table>
</body>
</html>
