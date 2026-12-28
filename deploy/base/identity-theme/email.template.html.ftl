<#-- One quiet sheet around each of the cell's mails, in the language of the
     person it is for. Words are in email.messages_<language>.properties. -->
<#-- Where they begin (E-981): the start page, or the console. -->
<#assign home = (user.attributes["cell-home"])!("https://console." + realmName)>
<#-- The look of the cell's own mails (Letter.page in internal/cell/letterpage.go),
     in the reader's own light or dark: inline, since some mail programs drop
     the style of a page. In place of the agent's face stands whose place it is, by the first letter of its name. -->
<#-- preview is what the inbox shows beside the subject. -->
<#macro emailLayout title="" from=realmName preview="">
<!doctype html>
<html lang="${locale.language}">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><meta name="color-scheme" content="light dark"><meta name="supported-color-schemes" content="light dark">
<title>${title}</title>
<style>@media (prefers-color-scheme:dark){.paper{background:#0e0f11!important;color:#f1f2f4!important}.sheet{background-color:#1b1c1f!important}.ink{color:#f1f2f4!important}.say{color:#d0d1d5!important}.quiet{color:#a4a5a8!important}.line{border-color:#33343a!important}.box{background:#26272b!important}.go,.tile{background:#f1f2f4!important;color:#121317!important}}
@media (max-width:480px){.pad{padding-left:22px!important;padding-right:22px!important}.go{display:block!important;text-align:center!important}.gow{width:100%!important}.name,.is{display:block!important;width:auto!important}.name{padding-bottom:0!important}.is{padding-top:0!important;padding-left:18px!important}}</style></head>
<body class="paper" style="margin:0;padding:0;background:#f1f2f5;font:16px/1.55 'Plus Jakarta Sans',system-ui,-apple-system,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#121317">
<#if preview?has_content><div style="display:none;max-height:0;overflow:hidden;opacity:0">${preview}<#list 1..60 as _>&#847;&zwnj;&nbsp;</#list></div></#if>
<table role="presentation" class="paper" width="100%" cellpadding="0" cellspacing="0" style="background:#f1f2f5"><tr><td align="center" style="padding:32px 12px">
<table role="presentation" class="sheet" width="100%" cellpadding="0" cellspacing="0" style="max-width:560px;background-color:#ffffff;border-radius:20px;overflow:hidden;text-align:left">
<tr><td class="pad" style="padding:36px 36px 22px;background-image:radial-gradient(ellipse 60% 100% at 5% 0,rgba(66,133,222,.26),rgba(66,133,222,0)),radial-gradient(ellipse 50% 100% at 52% 0,rgba(124,108,240,.24),rgba(124,108,240,0)),radial-gradient(ellipse 55% 100% at 100% 0,rgba(38,166,109,.22),rgba(38,166,109,0))"><table role="presentation" cellpadding="0" cellspacing="0"><tr><td class="tile" width="56" height="56" align="center" bgcolor="#121317" style="width:56px;height:56px;background:#121317;border-radius:15px;color:#ffffff;font-size:26px;font-weight:700;line-height:1">${from[0..0]?upper_case}</td><td class="ink" style="padding:0 0 0 14px;color:#121317;font-size:17px;font-weight:600">${from}</td></tr></table></td></tr>
<tr><td class="pad" style="padding:8px 36px 34px;overflow-wrap:anywhere">
<h1 class="ink" style="margin:0 0 12px;color:#121317;font-size:28px;line-height:1.18;font-weight:700;letter-spacing:-0.025em">${title}</h1>
<#nested>
</td></tr>
</table>
</td></tr></table>
</body>
</html>
</#macro>
<#macro say><p class="say" style="margin:0 0 14px;color:#3b3d43"><#nested></p></#macro>
<#macro small><p class="quiet" style="margin:0 0 12px;color:#5c5e63;font-size:14px"><#nested></p></#macro>
<#macro go says><table role="presentation" class="gow" cellpadding="0" cellspacing="0" style="margin:24px 0 28px"><tr><td class="go" bgcolor="#121317" style="background:#121317;border-radius:999px;mso-padding-alt:13px 26px"><a class="go" href="${link}" style="display:inline-block;padding:13px 26px;border-radius:999px;background:#121317;color:#ffffff;font-weight:600;line-height:1.3;text-decoration:none">${says}</a></td></tr></table></#macro>
<#macro account>
<table role="presentation" class="box" width="100%" cellpadding="0" cellspacing="0" style="margin:0 0 20px;background:#f4f5f7;border-radius:14px;font-size:15px">
<tr><td class="quiet name" width="30%" style="padding:14px 12px 5px 18px;color:#5c5e63;vertical-align:top;white-space:nowrap">${msg("cellUsername")}</td><td class="ink is" style="padding:14px 18px 5px 0;color:#121317;font-weight:600;vertical-align:top">${user.username}</td></tr>
<tr><td class="quiet name" style="padding:5px 12px 14px 18px;color:#5c5e63;vertical-align:top;white-space:nowrap">${msg("cellSignInAt")}</td><td class="is" style="padding:5px 18px 14px 0;font-weight:600;vertical-align:top"><a class="ink" href="${home}" style="color:#121317">${home?replace("https://", "")}</a></td></tr>
</table>
</#macro>
