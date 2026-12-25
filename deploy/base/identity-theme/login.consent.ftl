<#import "template.ftl" as layout>
<#-- What an assistant or a program may do for the person, and their yes.
     Keycloak's own page with the same fields, in plain paragraphs: its
     sentences were headings, which a screen reader lists as places to go. -->
<@layout.registrationLayout bodyClass="oauth"; section>
    <#assign who = client.name?has_content?then(advancedMsg(client.name!""), client.clientId)>
    <#if section = "header">
        <#if client.attributes.logoUri??><img src="${client.attributes.logoUri}" alt=""></#if>
        ${msg("oauthGrantTitle", who)}
    <#elseif section = "form">
        <div id="kc-oauth">
            <p class="quiet">${msg("oauthGrantRequest")}</p>
            <#if oauth.clientScopesRequested??>
            <ul>
                <#list oauth.clientScopesRequested as scope>
                <li><span>${advancedMsg(scope.consentScreenText)}<#if scope.parameterizedScopeParameter??>: <b>${scope.parameterizedScopeParameter}</b></#if></span></li>
                </#list>
            </ul>
            </#if>
            <#if client.attributes.policyUri?? || client.attributes.tosUri??>
            <p class="quiet">
                ${msg("oauthGrantInformation", who)}
                <#if client.attributes.tosUri??>${msg("oauthGrantReview")} <a href="${client.attributes.tosUri}" target="_blank">${msg("oauthGrantTos")}</a></#if>
                <#if client.attributes.policyUri??>${msg("oauthGrantReview")} <a href="${client.attributes.policyUri}" target="_blank">${msg("oauthGrantPolicy")}</a></#if>
            </p>
            </#if>
            <form action="${url.oauthAction}" method="post">
                <input type="hidden" name="code" value="${oauth.code}">
                <div class="buttons">
                    <input class="btn btn-primary btn-lg" name="accept" id="kc-login" type="submit" value="${msg("doYes")}">
                    <input class="btn btn-secondary btn-lg" name="cancel" id="kc-cancel" type="submit" value="${msg("doNo")}">
                </div>
            </form>
        </div>
    </#if>
</@layout.registrationLayout>
