<#-- The cell's sign-in pages: the console's look, not the identity
     product's (a sign-in page in another product's look on this domain is
     what browsers flag as phishing). Keycloak's own pages fill the
     sections; this file is the frame around them, with the light beside it
     (login.light.js) that shows how it goes. -->
<#macro registrationLayout bodyClass="" displayInfo=false displayMessage=true displayRequiredFields=false>
<#assign wrong = (message?has_content && message.type = "error") || pageId = "error" || pageId = "login-page-expired">
<#-- The link to a new password is out (E-933): the sign-in page says so and nothing else. -->
<#assign sent = pageId = "login" && message?has_content && message.type = "success">
<!DOCTYPE html>
<html class="${properties.kcHtmlClass!}" lang="${lang}">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
    <meta name="robots" content="noindex, nofollow">
    <meta name="color-scheme" content="dark light">
    <title>${title!} - ${realm.displayName!realm.name}</title>
    <script>
        // The tone the person chose in the console (it leaves it in this cookie), else the console's own: dark.
        (function (m) {
            var tone = m ? m[1] : "dark";
            if (tone === "system") tone = matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark";
            document.documentElement.dataset.tone = tone;
        })(/(?:^|; )cell_tone=(dark|light|system)/.exec(document.cookie));
    </script>
    <link rel="icon" type="image/svg+xml" href="${url.resourcesPath}/img/mark.svg?v=${properties.cellVersion}">
    <link rel="preload" href="${url.resourcesPath}/fonts/jakarta.woff2" as="font" type="font/woff2" crossorigin>
    <#list (properties.styles!"")?split(' ') as style><#if style?has_content>
    <link href="${url.resourcesPath}/${style}?v=${properties.cellVersion}" rel="stylesheet">
    </#if></#list>
    <#if scripts??><#list scripts as script>
    <script src="${script}" type="text/javascript"></script>
    </#list></#if>
    <script type="module">
        <#outputformat "JavaScript">
        import { startSessionPolling } from ${(url.resourcesPath + "/js/authChecker.js")?c};
        startSessionPolling(${url.ssoLoginInOtherTabsUrl?c});
        </#outputformat>
    </script>
    <#if authenticationSession??>
    <script type="module">
        <#outputformat "JavaScript">
        import { checkAuthSession } from ${(url.resourcesPath + "/js/authChecker.js")?c};
        checkAuthSession(${authenticationSession.authSessionIdHash?c});
        </#outputformat>
    </script>
    </#if>
</head>
<body class="${bodyClass}<#if pageId = "info" && !messageHeader?? && !requiredActions??> said</#if>" data-page-id="login-${pageId}">
<canvas class="light" aria-hidden="true" data-mood="<#if wrong>sorry<#elseif pageId = "info" || sent>happy<#elseif pageId = "login" || pageId = "logout-confirm" || pageId = "login-update-password">awake<#else>ask</#if>"></canvas>
<div class="brand">
    <svg viewBox="0 0 32 32" width="22" height="22" fill="currentColor" aria-hidden="true"><rect width="18" height="8" rx="1"/><path d="M0 11a1 1 0 0 1 1-1h16a1 1 0 0 1 1 1v6a1 1 0 0 1-1 1H1a1 1 0 0 1-1-1z"/><path d="M32 31a1 1 0 0 1-1 1H9a1 1 0 0 1-1-1v-6a1 1 0 0 1 1-1h14a1 1 0 0 0 1-1V9a1 1 0 0 1 1-1h6a1 1 0 0 1 1 1z"/></svg>
    <span>${realm.displayName!realm.name}</span>
</div>
<main class="shell">
    <h1 id="kc-page-title"><#if pageId = "login-otp">${msg("cellOneMore")}<#elseif sent>${msg("cellLookAtMail")}<#else><#nested "header"></#if></h1>
    <#if pageId = "login" && !sent>
    <script>
        (function (h) {
            document.getElementById("kc-page-title").textContent = h < 5 || h > 17 ? "${msg("cellEvening")}" : h < 12 ? "${msg("cellMorning")}" : "${msg("cellDay")}";
        })(new Date().getHours());
    </script>
    </#if>
    <#if auth?has_content && auth.showUsername() && !auth.showResetCredentials()>
        <#nested "show-username">
        <div class="who">
            <span class="who-name">${auth.attemptedUsername}</span>
            <a href="${url.loginRestartFlowUrl}" class="who-reset">${msg("cellNotYou")}</a>
        </div>
    </#if>
    <section class="body">
        <#-- App-initiated actions should not see warnings about the action they asked for. -->
        <#if displayMessage && message?has_content && (message.type != 'warning' || !isAppInitiatedAction??)>
            <div class="alert alert-${message.type}" role="<#if message.type = 'error'>alert<#else>status</#if>">
                ${kcSanitize(message.summary)?no_esc}
            </div>
        </#if>

        <#if pageId = "login-update-password" && !wrong && (passwordPolicies.length)??><p class="rule">${msg("cellAtLeast", passwordPolicies.length)}</p></#if>
        <#if sent>
        <p class="info">${msg("cellNoMail")}</p>
        <p class="info"><a href="${url.loginRestartFlowUrl}">${msg("backToLogin")}</a></p>
        <#else>
        <#nested "form">
        </#if>

        <#if pageId = "login" && !wrong && !sent>
        <script>
            // The person whom the link of a new cell made an account for
            // (E-681): the console brings its one-time password along after
            // the #, and the next page asks for one of their own. Only from
            // the console's address, so no other page signs anyone in here;
            // sent beside the fields, so no browser offers to keep it.
            (function (first) {
                if (!first) return;
                history.replaceState(null, "", location.pathname + location.search);
                var fields = document.getElementById("kc-form-login"), name = document.getElementById("username");
                if (!fields || !name || !name.value || document.referrer !== location.origin.replace("//auth.", "//console.") + "/") return;
                document.getElementById("kc-page-title").textContent = "${msg("cellComeIn")}";
                fields.hidden = true;
                var send = document.createElement("form");
                send.method = "post";
                send.action = fields.action;
                [["username", name.value], ["password", first[1]]].forEach(function (f) {
                    var i = document.createElement("input");
                    i.type = "hidden"; i.name = f[0]; i.value = f[1];
                    send.appendChild(i);
                });
                document.body.appendChild(send);
                send.submit();
            })(/^#first=([A-Za-z0-9]+)$/.exec(location.hash));
        </script>
        </#if>

        <#if auth?has_content && auth.showTryAnotherWayLink()>
            <form id="kc-select-try-another-way-form" action="${url.loginAction}" method="post">
                <input type="hidden" name="tryAnotherWay" value="on">
                <button type="submit" class="link">${msg("doTryAnotherWay")}</button>
            </form>
        </#if>

        <#nested "socialProviders">

        <#if displayInfo>
            <div class="info"><#nested "info"></div>
        </#if>
    </section>
    <#if pageId = "login" && !sent || pageId = "login-otp" || wrong><p class="foot">${msg("cellFoot")}</p></#if>
</main>
<script type="module" src="${url.resourcesPath}/js/light.js?v=${properties.cellVersion}"></script>
</body>
</html>
</#macro>
