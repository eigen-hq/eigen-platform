<#-- One quiet sheet around each of the cell's mails, in the language of the
     person it is for. Words are in email.messages_<language>.properties. -->
<#-- Where they begin (E-981): the start page, or the console. -->
<#assign home = (user.attributes["cell-home"])!("https://console." + realmName)>
<#-- The look of the cell's own mails (mailStyle in internal/cell/letter.go), in
     the reader's own light or dark: inline, since some mail programs drop the
     style of a page. -->
<#macro emailLayout title="" from=realmName>
<!doctype html>
<html lang="${locale.language}">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><meta name="color-scheme" content="light dark">
<title>${title}</title>
<style>@media (prefers-color-scheme:dark){.paper{background:#0e0f11!important;color:#f1f2f4!important}.sheet{background:#1b1c1f!important}.quiet{color:#a4a5a8!important}.lines{border-color:#33343a!important}.go{background:#f1f2f4!important;color:#121317!important}.at{color:#f1f2f4!important}}</style></head>
<body class="paper" style="margin:0;padding:32px 16px;background:#f1f2f5;font:16px/1.5 'Plus Jakarta Sans',system-ui,-apple-system,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#121317">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0"><tr><td align="center">
<table role="presentation" class="sheet" width="100%" cellpadding="0" cellspacing="0" style="max-width:520px;background:#ffffff;border-radius:20px">
<tr><td style="padding:28px">
<p class="quiet" style="margin:0 0 20px;color:#5c5e63;font-weight:500">${from}</p>
<h1 style="margin:0 0 12px;font-size:26px;line-height:1.2;font-weight:700;letter-spacing:-0.025em">${title}</h1>
<#nested>
</td></tr>
</table>
</td></tr></table>
</body>
</html>
</#macro>
<#macro say><p style="margin:0 0 20px"><#nested></p></#macro>
<#macro small><p class="quiet" style="margin:0 0 12px;color:#5c5e63;font-size:14px"><#nested></p></#macro>
<#macro go says><p style="margin:0 0 24px"><a class="go" href="${link}" style="display:inline-block;padding:12px 22px;border-radius:999px;background:#121317;color:#ffffff;font-weight:600;text-decoration:none">${says}</a></p></#macro>
<#macro account>
<table role="presentation" class="lines" width="100%" cellpadding="0" cellspacing="0" style="margin:0 0 20px;border-top:1px solid #e3e4e8;border-bottom:1px solid #e3e4e8">
<tr><td class="quiet" style="padding:12px 16px 4px 0;color:#5c5e63;white-space:nowrap">${msg("cellUsername")}</td><td width="100%" style="padding:12px 0 4px"><strong>${user.username}</strong></td></tr>
<tr><td class="quiet" style="padding:4px 16px 12px 0;color:#5c5e63;white-space:nowrap;vertical-align:top">${msg("cellSignInAt")}</td><td style="padding:4px 0 12px"><a class="at" href="${home}" style="color:#121317">${home?replace("https://", "")}</a></td></tr>
</table>
</#macro>
