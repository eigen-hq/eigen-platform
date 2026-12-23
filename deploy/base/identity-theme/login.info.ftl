<#import "template.ftl" as layout>
<#-- What the identity has to say between two pages. The link of an invite
     (E-79) leads here first, so that a mail program that looks at the link
     does not use it up: it says hello and what comes next. -->
<@layout.registrationLayout displayMessage=false; section>
    <#if section = "header">
        <#if messageHeader??>${kcSanitize(msg("${messageHeader}"))?no_esc}<#else>${message.summary}</#if>
    <#elseif section = "form">
    <div id="kc-info-message">
        <#if requiredActions??>
        <p class="instruction"><#if requiredActions?seq_contains("UPDATE_PASSWORD")>${msg("cellFirstPassword")}<#else><#list requiredActions as a>${kcSanitize(msg("requiredAction." + a))?no_esc}<#sep>, </#list></#if></p>
        <#elseif messageHeader??>
        <p class="instruction">${message.summary}</p>
        </#if>
        <#if !skipLink??>
            <#if pageRedirectUri?has_content>
                <p><a href="${pageRedirectUri}">${msg("backToApplication")}</a></p>
            <#elseif actionUri?has_content>
                <p><a href="${actionUri}">${msg("proceedWithAction")}</a></p>
            <#elseif (client.baseUrl)?has_content>
                <p><a href="${client.baseUrl}">${msg("backToApplication")}</a></p>
            </#if>
        </#if>
    </div>
    </#if>
</@layout.registrationLayout>
