<#-- A forgotten password (E-933): the link to a new one, in the look of the
     invite. -->
<#import "template.ftl" as mail>
<@mail.emailLayout title=msg("cellNewPassword") preview=msg("cellNewPasswordSay")>
<@mail.say>${msg("cellNewPasswordSay")}</@mail.say>
<@mail.go says=msg("cellChooseNew")/>
<@mail.account/>
<@mail.small>${msg("cellLinkOnce", linkExpirationFormatter(linkExpiration))}</@mail.small>
<@mail.small>${msg("cellNotYou")}</@mail.small>
</@mail.emailLayout>
