<#-- One quiet sheet around each of the cell's mails, in the language of the
     person it is for. Words are in email.messages_<language>.properties. -->
<#-- Where they begin (E-981): the start page, or the console. -->
<#assign home = (user.attributes["cell-home"])!("https://console." + realmName)>
<#-- The look of the cell's own mails (Letter.page in internal/cell/letterpage.go),
     in the reader's own light or dark: inline, since some mail programs drop
     the style of a page. In place of the agent's face stands whose place it is. -->
<#-- preview is what the inbox shows beside the subject. -->
<#macro emailLayout title="" from=realmName preview="">
<!doctype html>
<html lang="${locale.language}">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><meta name="color-scheme" content="light dark"><meta name="supported-color-schemes" content="light dark">
<title>${title}</title>
<style>@media (prefers-color-scheme:dark){.paper{background:#0e0f11!important;color:#f1f2f4!important}.sheet{background-color:#1b1c1f!important}.ink{color:#f1f2f4!important}.quiet{color:#a4a5a8!important}.line{border-color:#33343a!important}.box{background:#26272b!important}.go{background:#f1f2f4!important;color:#121317!important}}
@media (max-width:480px){.pad{padding-left:22px!important;padding-right:22px!important}.go{display:block!important;text-align:center!important}.gow{width:100%!important}}</style></head>
<body class="paper" style="margin:0;padding:0;background:#f1f2f5;font:16px/1.55 'Plus Jakarta Sans',system-ui,-apple-system,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#121317">
<#if preview?has_content><div style="display:none;max-height:0;overflow:hidden;opacity:0">${preview}<#list 1..60 as _>&#847;&zwnj;&nbsp;</#list></div></#if>
<table role="presentation" class="paper" width="100%" cellpadding="0" cellspacing="0" style="background:#f1f2f5"><tr><td align="center" style="padding:32px 12px">
<table role="presentation" class="sheet" width="100%" cellpadding="0" cellspacing="0" style="max-width:560px;background-color:#ffffff;border-radius:20px;overflow:hidden;text-align:left">
<tr><td class="pad ink" style="padding:26px 36px;color:#121317;font-weight:600;background-image:linear-gradient(110deg,rgba(38,166,109,.13),rgba(66,133,222,.13),rgba(214,138,20,.11),rgba(226,75,79,.11))">${from}</td></tr>
<tr><td class="pad" style="padding:24px 36px 32px;overflow-wrap:anywhere">
<h1 class="ink" style="margin:0 0 14px;color:#121317;font-size:26px;line-height:1.22;font-weight:700;letter-spacing:-0.02em">${title}</h1>
<#nested>
</td></tr>
</table>
</td></tr></table>
</body>
</html>
</#macro>
<#macro say><p style="margin:0 0 14px"><#nested></p></#macro>
<#macro small><p class="quiet" style="margin:0 0 12px;color:#5c5e63;font-size:14px"><#nested></p></#macro>
<#macro go says><table role="presentation" class="gow" cellpadding="0" cellspacing="0" style="margin:24px 0 28px"><tr><td class="go" bgcolor="#121317" style="background:#121317;border-radius:999px;mso-padding-alt:13px 26px"><a class="go" href="${link}" style="display:inline-block;padding:13px 26px;border-radius:999px;background:#121317;color:#ffffff;font-weight:600;line-height:1.3;text-decoration:none">${says}</a></td></tr></table></#macro>
<#macro account>
<table role="presentation" class="box" width="100%" cellpadding="0" cellspacing="0" style="margin:0 0 20px;background:#f4f5f7;border-radius:14px">
<tr><td style="padding:16px 20px 0"><span class="quiet" style="color:#5c5e63;font-size:14px">${msg("cellUsername")}</span><br><strong>${user.username}</strong></td></tr>
<tr><td style="padding:10px 20px 16px"><span class="quiet" style="color:#5c5e63;font-size:14px">${msg("cellSignInAt")}</span><br><a class="ink" href="${home}" style="color:#121317">${home?replace("https://", "")}</a></td></tr>
</table>
</#macro>
