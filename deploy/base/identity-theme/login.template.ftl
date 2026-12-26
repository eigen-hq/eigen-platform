<#-- The cell's sign-in pages: the console's look, not the identity
     product's (a sign-in page in another product's look on this domain is
     what browsers flag as phishing). Keycloak's own pages fill the
     sections; this file is the frame around them, with the light beside it
     (login.light.js) that shows how it goes. -->
<#-- Who asks to act for the person, in the person's language: what the cell adds to a name
     (internal/keycloak/assistants.go) is said here, the name itself stays as it is. -->
<#function asking client>
    <#local name = client.name!"">
    <#if name == "Your assistant in the cell">
        <#return msg("cellOwnAssistant")>
    <#elseif name == "An assistant on this computer">
        <#return msg("cellSomeAssistant")>
    <#elseif name?ends_with(" on this computer")>
        <#return msg("cellOnThisComputer", name?remove_ending(" on this computer"))>
    <#elseif name?ends_with(" and this computer")>
        <#return msg("cellAndThisComputer", name?remove_ending(" and this computer")?replace(" and ", ", "))>
    </#if>
    <#return name?has_content?then(advancedMsg(name), client.clientId)>
</#function>
<#macro registrationLayout bodyClass="" displayInfo=false displayMessage=true displayRequiredFields=false>
<#assign wrong = (message?has_content && message.type = "error") || pageId = "error" || pageId = "login-page-expired">
<#-- The link to a new password is out (E-933): the sign-in page says so and nothing else. -->
<#assign sent = pageId = "login" && message?has_content && message.type = "success">
<#assign heading><#if pageId = "login-otp">${msg("cellOneMore")}<#elseif sent>${msg("cellLookAtMail")}<#else><#nested "header"></#if></#assign>
<#-- The company's name once it has one (E-1130), else the cell's domain. -->
<#assign place = kcSanitize(realm.displayNameHtml!realm.name)>
<!DOCTYPE html>
<html class="${properties.kcHtmlClass!}" lang="${lang}">
<head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
    <meta name="robots" content="noindex, nofollow">
    <meta name="color-scheme" content="dark light">
    <title><#if pageId = "login" && !sent>${msg("doLogIn")}<#else>${heading?markup_string?replace("<[^>]*>", "", "r")?trim?no_esc}</#if> - ${place?no_esc}</title>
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
<body spellcheck="false" class="${bodyClass}<#if pageId = "info" && !messageHeader?? && !requiredActions??> said</#if>" data-page-id="login-${pageId}">
<canvas class="light" aria-hidden="true" data-mood="<#if wrong>sorry<#elseif pageId = "info" || sent>happy<#elseif pageId = "login" || pageId = "logout-confirm" || pageId = "login-update-password">awake<#else>ask</#if>"></canvas>
<header class="brand">
    <svg viewBox="0 0 32 32" width="22" height="22" fill="currentColor" aria-hidden="true"><rect width="18" height="8" rx="1"/><path d="M0 11a1 1 0 0 1 1-1h16a1 1 0 0 1 1 1v6a1 1 0 0 1-1 1H1a1 1 0 0 1-1-1z"/><path d="M32 31a1 1 0 0 1-1 1H9a1 1 0 0 1-1-1v-6a1 1 0 0 1 1-1h14a1 1 0 0 0 1-1V9a1 1 0 0 1 1-1h6a1 1 0 0 1 1 1z"/></svg>
    <span>${place?no_esc}</span>
</header>
<main class="shell">
    <h1 id="kc-page-title">${heading}</h1>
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
            <div id="cell-says" class="alert alert-${message.type}" role="<#if message.type = 'error'>alert<#else>status</#if>">
                ${kcSanitize(message.summary)?no_esc}
            </div>
        </#if>

        <#-- An assistant is connected with the password each time (E-1142), so the page says what it is for.
             Someone who stays signed in here is asked now and then all the same (E-1141). -->
        <#if pageId = "login" && !sent && (client.clientId)?? && (client.clientId?starts_with("cell-assistant-") || client.clientId?starts_with("https://"))>
        <p class="rule">${msg("cellConnects", asking(client))}</p>
        <#elseif pageId = "login" && !wrong && !message?has_content && (login.rememberMe)??><p class="rule">${msg("cellNowAndThen")}</p></#if>
        <#if pageId = "login-update-password" && !wrong && (passwordPolicies.length)??><p class="rule">${msg("cellAtLeast", passwordPolicies.length)}</p></#if>
        <#if sent>
        <p class="info">${msg("cellNoMail")}</p>
        <p class="info"><a href="${url.loginRestartFlowUrl}">${msg("backToLogin")}</a></p>
        <#else>
        <#nested "form">
        <script>
            // What is wrong belongs to its field: a screen reader says both together (E-1090).
            (function () {
                function tie(field, says) {
                    if (field && says) field.setAttribute("aria-describedby", ((field.getAttribute("aria-describedby") || "") + " " + says.id).trim());
                }
                document.querySelectorAll(".body [aria-invalid]").forEach(function (i) {
                    if (i.getAttribute("aria-invalid") !== "true") return i.removeAttribute("aria-invalid");
                    tie(i, i.closest(".field").querySelector(".field-error") || document.querySelector(".field-error"));
                });
                // Or to the form: then it is read with the field the cursor is in.
                tie(document.querySelector(".body [autofocus], .body .input"), document.querySelector("#cell-says.alert-error"));
            })();
        </script>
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

        <#-- Who just chose a password signs in with it next (E-1130): the
             browser keeps it with their name, and the sign-in page, in the
             same tab, knows the name already. -->
        <#if pageId = "login-update-password" && username?has_content>
        <script>
            (function (form) {
                var name = document.createElement("input");
                name.type = "text"; name.autocomplete = "username"; name.value = <#outputformat "JavaScript">${username?c}</#outputformat>; name.hidden = true;
                form.prepend(name);
                form.addEventListener("submit", function () { sessionStorage.setItem("cell-name", name.value); });
            })(document.getElementById("kc-passwd-update-form"));
        </script>
        <#elseif pageId = "login" && !wrong && !sent>
        <script>
            (function (known, name, password) {
                sessionStorage.removeItem("cell-name");
                if (!known || !name || !password || name.value) return;
                name.value = known;
                password.focus();
            })(sessionStorage.getItem("cell-name"), document.getElementById("username"), document.getElementById("password"));
        </script>
        </#if>

        <#-- The box says which device it is for (E-1141), and the cursor stands
             in the first field that is still empty. -->
        <#if pageId = "login" && !sent>
        <script>
            (function (stay, name, password) {
                if (stay) {
                    var which = document.createElement("small");
                    which.textContent = <#outputformat "JavaScript">${msg("cellStayWhere")?c}</#outputformat>;
                    stay.parentNode.append(which);
                }
                if (password && (!name || name.value)) password.focus();
            })(document.getElementById("rememberMe"), document.getElementById("username"), document.getElementById("password"));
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
    <#-- The page speaks the browser's language or, once known, the person's; who reads another picks it here (E-1130). -->
    <#if realm.internationalizationEnabled && locale.supported?size gt 1>
    <nav class="tongues" aria-label="${msg("languages")}">
        <#list locale.supported as l><#if l.languageTag != locale.currentLanguageTag><a href="${l.url}" lang="${l.languageTag}" hreflang="${l.languageTag}">${l.label}</a></#if></#list>
    </nav>
    </#if>
</main>
<script type="module" src="${url.resourcesPath}/js/light.js?v=${properties.cellVersion}"></script>
</body>
</html>
</#macro>
