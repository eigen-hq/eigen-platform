<#-- What an invite says, for the mail's page and its plain text: who sent
     it, for which company, and what it opens. The API leaves these on the
     account (internal/keycloak, signInvite). The day it ends is written in
     the language of the mail. -->
<#-- The link is the platform's own, which ends with the next invite (E-1132). -->
<#global link = (user.attributes["cell-invite-link"])!link>
<#setting locale=locale.language>
<#assign first = ((user.attributes["cell-first"])!"") == "true">
<#assign inviter = (user.attributes["cell-inviter"])!"">
<#assign place = (user.attributes["cell-inviter-company"])!realmName>
<#-- Someone from outside (E-939) is told which apps they are let in to, one a line, and until which day. -->
<#assign apps = ((user.attributes["cell-inviter-opens"])!"")?split("\n")>
<#assign opens = "">
<#list apps as a><#assign opens += (a?index = 0)?then("", a?is_last?then(" " + msg("cellAnd") + " ", ", ")) + a></#list>
<#assign until = (user.attributes["cell-inviter-until"])!"">
<#if first><#assign title = msg("cellReady")><#elseif inviter?has_content><#assign title = msg("cellInvited", inviter)><#else><#assign title = msg("cellAccount")></#if>
<#if first><#assign says = msg("cellReadySay", realmName)>
<#elseif apps?first?has_content && until?has_content><#assign says = msg("cellOpensUntil", opens, place, until?date("yyyy-MM-dd")?string(msg("cellDay")))>
<#elseif apps?first?has_content><#assign says = msg("cellOpens", opens, place)>
<#else><#assign says = msg("cellOpensAll", place)></#if>
